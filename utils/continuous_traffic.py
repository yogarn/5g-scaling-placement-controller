from concurrent.futures import ThreadPoolExecutor
import threading
import time

from utils.ue_lifecycle import plan_assignments

SAFETY_ABORT_IN_FLIGHT_PER_UE = 200

# START triggered by run_method di campaign.py
# ini dijalankan di host UE sbg runner
def run_continuous_phases(phases, durations, lifecycle, images, assignments, urls,
                          rps, dispatch, emit, publisher_factory=None,
                          initial_probe=None, *, safety_in_flight_limit=SAFETY_ABORT_IN_FLIGHT_PER_UE):
    # plans ini lokasi setiap UE per fase nya. satu array isinya spt: {0:0, 1:0, 2:1, 3:1, ...} dgn pola {UE:gNB, ...}
    # offsets simply jarak per 120s fase aja, e.g., [0, 120, 240, ...]
    plans, offsets = [], [0.0]
    previous = {}
    # ini buat planning lokasi UE nya
    # jadi ketika program start, setiap UE udah tau bakal jalan di gNB mana pada fase berapa
    # setiap UE udah ada catatannya sendiri
    # yh mirip mirip konsep papermob gt
    for phase, duration in zip(phases, durations):
        previous = plan_assignments(previous, [phase[f'gnb{s}_ues'] for s in (1, 2, 3)])
        plans.append(previous)
        offsets.append(offsets[-1] + duration)
    count = max(len(p) for p in plans)
    condition = threading.Condition()
    stop = threading.Event()
    # ini session UE nya, masing-masing 1 array
    # kalau satu UE bisa pakai 2 gNB di beda fase, berarti ada 2 states
    states = [{'session': None, 'publisher': None, 'pending': 0} for _ in range(count)]
    # ini counter aja buat hitung requests yg dijadwal, dikirim, missed
    stats = [{i: dict(scheduled=0, started=0, completed=0, successes=0, missed=0,
                      transition_missed=0) for i in plan} for plan in plans]
    phase_pending = [0] * len(phases)
    scheduler_done = [0] * len(phases)
    announced = [False] * len(phases)
    errors = []
    active_phase = [0]

    # after this, jump to the end of the file
    # the main file continues there

    def before_change(index):
        with condition:
            state = states[index]
            old = state['session']
            # kosongin sesi dulu
            state['session'] = None
            # emit log kalau UE pindah
            emit({'event': 'ue_transition_start', 'ue_index': index,
                  'phase': phases[active_phase[0]]['phase'],
                  'start_time': time.time(), 'previous_site': old['site'] if old else None})
            # tungguin requests yg blm selesai
            while state['pending'] and not stop.is_set():
                condition.wait(0.05)
            if stop.is_set():
                raise RuntimeError('traffic stopped during UE transition')
            publisher, state['publisher'] = state['publisher'], None
        if publisher is not None:
            # tutup telemetri dari UE dgn IP lama
            publisher.close()

    def after_change(index, session):
        # setup publisher telemetry dgn IP yg baru didapet
        publisher = publisher_factory(session['ip']) if publisher_factory and session else None
        with condition:
            # isi sesi barunya
            states[index]['session'] = session
            states[index]['publisher'] = publisher
            # emit log nya
            emit({'event': 'ue_transition_end', 'ue_index': index, 'end_time': time.time(),
                  'phase': phases[active_phase[0]]['phase'],
                  'site': session['site'] if session else None,
                  'source_address': session['ip'] if session else None,
                  'interface': session.get('iface') if session else None})
            condition.notify_all()

    def fail(exc):
        with condition:
            errors.append(exc)
            stop.set()
            condition.notify_all()

    def check():
        if errors:
            raise RuntimeError(f'continuous traffic worker failed: {errors[0]}') from errors[0]

    # penanda start fase
    # record daftar UE, gnb mana, start time, trs mulai buka pintu untuk start UE kirim
    def phase_start(pi):
        plan, phase = plans[pi], phases[pi]
        order = sorted(plan, key=lambda i: (plan[i], i))
        ues = [{'ue_index': i, 'group': f'gnb-{plan[i] + 1}',
                'source_address': lifecycle.subscribers[i][plan[i]]['ip']}
               for i in order]
        emit({'event': 'phase_start', **phase, 'start_time': wall_start + offsets[pi],
              'duration_s': durations[pi], 'rps_per_ue': rps, 'ues': ues,
              'phase_transition': 'continuous',
              'switching': 'continuous-unaffected; moving UEs stop-and-reattach'})
        with condition:
            announced[pi] = True
            condition.notify_all()
        print(f"[RUN] {phase['phase']}: {pi + 1}/{len(phases)}; continuous traffic; "
              f"{len(plan)} UEs for {durations[pi]:g}s at {rps:g} RPS/UE", flush=True)

    def request(pi, index, slot, slot_time, session, publisher):
        stat = stats[pi][index]
        try:
            actual = time.monotonic()
            with condition:
                # cek telat lagi
                if stop.is_set() or actual >= mono_start + offsets[pi + 1] or actual > slot_time + period * 0.25:
                    stat['missed'] += 1
                    return
                stat['started'] += 1
            image_index = assignments[index]
            image = images[image_index]
            group = f"gnb-{session['site'] + 1}"
            try:
                # kirim actual requests via uesimtun
                result = dispatch(urls[group], image, session['ip'], publisher, site=group)
            except TypeError:
                result = dispatch(urls[group], image, session['ip'], publisher)
            with condition:
                stat['completed'] += 1
                stat['successes'] += int(result['success'])
                # write response requests ke requests.jsonl
                emit({'event': 'request', 'phase': phases[pi]['phase'], 'group': group,
                      'source_address': session['ip'], 'ue_index': index,
                      'url': urls[group].geturl() if hasattr(urls[group], 'geturl') else urls[group],
                      'method': 'POST', 'image_index': image_index,
                      'image_filename': image['filename'], 'slot': slot,
                      'scheduled_offset_s': slot_time - mono_start - offsets[pi],
                      'dispatch_offset_s': actual - mono_start - offsets[pi],
                      'attempt': stat['completed'], **result})
        except Exception as exc:
            fail(exc)
        finally:
            with condition:
                states[index]['pending'] -= 1
                phase_pending[pi] -= 1
                condition.notify_all()

    # ini dia bukan UE yg kirim requests, tapi untuk decide aja kapan kirim
    # ini di run setiap UE di background
    # satu function ini mewakili 1 UE
    def scheduler(index):
        try:
            # konsepnya fire and forget
            # ga nunggu hasil response, dan terus kirim next requests sesuai 5 rps atau period
            with ThreadPoolExecutor(max_workers=safety_in_flight_limit) as pool:
                futures = []
                # loop per phase
                for pi, plan in enumerate(plans):
                    # kalau UE ga dipakai di fase ini, skip
                    if index not in plan:
                        continue
                    order = sorted(plan, key=lambda i: (plan[i], i))
                    # perlu offset requests, sehingga tdk momentary spike, i.e., 24 UE fire at the same time
                    # sehingga dalam 1 jadwal kirim requests (per 200ms)
                    # jadwal kirimnya dibagi rata ke semua UE, sehingga ga barengan, tapi ttp sesuai jadwal per 200ms
                    # offset = (posisi UE ke berapa / total UE) * 0.2s
                    # sehingga ketika 3 UE urutannya: 0s; 0.06s; 0.13s => all 3 still < 200ms first frame
                    offset = order.index(index) / len(plan) * period
                    # slot ini slot requests, jumlahnya per requests
                    # ada 600 per fase (5rps x 120) => tiap slot berjarak 200ms
                    slot = 0
                    # ini akan run semua slot
                    # selama slot requests masih berada dlm fase tersebut
                    while offset + slot * period < durations[pi]:
                        # ini due date kapan requests harus di kirim
                        # offsets phase juga dipakai karena tiap fase slot reset
                        due = mono_start + offsets[pi] + offset + slot * period
                        # bobo dulu sampai jadwal kirim
                        # kalau misal no error, false, ga return
                        if stop.wait(max(0, due - time.monotonic())):
                            return
                        # nunggu dpt lock, karena satu active UE modify banyak hal, biar ga race condition
                        with condition:
                            # kalau misal fase blm diumumin, tunggu dulu, jgn mendahului
                            while not announced[pi] and not stop.is_set():
                                condition.wait(0.01)
                            if stop.is_set():
                                return
                            stat = stats[pi][index]
                            # record scheduled req
                            stat['scheduled'] += 1
                            state = states[index]
                            session = state['session']
                            # kalau UE blm berada di target gNB where he is belong
                            unavailable = session is None or session['site'] != plan[index]
                            if unavailable or time.monotonic() > due + period * 0.25:
                                # kalau ditungguin masih blm juga nongol
                                # record as missed
                                stat['missed'] += 1
                                stat['transition_missed'] += int(unavailable)
                            # kalau ada requests yg gak done yg melebihi limit
                            # abort
                            elif state['pending'] >= safety_in_flight_limit:
                                raise RuntimeError(
                                    f'open-loop safety abort: UE {index} reached {state["pending"]} '
                                    f'in-flight requests (safety limit {safety_in_flight_limit})'
                                )
                            else:
                                # mark requests as pending
                                # submit requests ke pool untuk dieksekusi
                                # continue ke func requests()
                                state['pending'] += 1
                                phase_pending[pi] += 1
                                futures.append(pool.submit(request, pi, index, slot, due,
                                                           dict(session), state['publisher']))
                        # next slot
                        slot += 1
                    with condition:
                        scheduler_done[pi] += 1
                        condition.notify_all()
                    futures = [future for future in futures if not future.done()]
                for future in futures:
                    future.result()
        except Exception as exc:
            fail(exc)

    # penanda fase selesai
    # records summary on that phase
    def phase_end(pi):
        if stop.wait(max(0, mono_start + offsets[pi + 1] - time.monotonic())):
            return
        with condition:
            while (scheduler_done[pi] < len(plans[pi]) or phase_pending[pi]) and not stop.is_set():
                condition.wait(0.05)
            if stop.is_set():
                return
            # tungguin semua UE done kirim dulu di fase ini
            per_ue = []
            for i, counters in stats[pi].items():
                s = dict(counters)
                s.update(ue_index=i, group=f'gnb-{plans[pi][i] + 1}',
                         source_address=lifecycle.subscribers[i][plans[pi][i]]['ip'],
                         attempts=s['completed'], failures=s['completed'] - s['successes'],
                         actual_start_rate=s['started'] / durations[pi],
                         request_coverage=s['completed'] / s['scheduled'] if s['scheduled'] else None)
                per_ue.append(s)
            totals = {k: sum(s[k] for s in per_ue)
                      for k in ('scheduled', 'started', 'completed', 'successes', 'failures', 'missed', 'transition_missed')}
            # emit summary ke requests.jsonl
            emit({'event': 'phase_end', **phases[pi], **totals,
                  'start_time': wall_start + offsets[pi], 'end_time': wall_start + offsets[pi + 1],
                  'drain_completed_time': time.time(),
                  'generation_duration_s': durations[pi], 'rps_per_ue': rps,
                  'attempts': totals['completed'],
                  'actual_start_rate': totals['started'] / durations[pi],
                  'request_coverage': totals['completed'] / totals['scheduled'] if totals['scheduled'] else None,
                  'per_ue': per_ue})
            print(f"[--] {phases[pi]['phase']}: {totals['completed']} completed, "
                  f"{totals['failures']} failed, {totals['missed']} missed "
                  f"({totals['transition_missed']} during attachment)", flush=True)

    # ini set jadi 5 rps
    # ekuivalen dgn kirim setiap 200ms (1/5)
    period = 1.0 / rps
    threads = []
    try:
        # sebelum fase 1 mulai, semua UE harus punya PDU dulu
        # thats why fase 1 biasanya aman, everything is ensured safe before start
        lifecycle.reconcile(plans[0], before_change, after_change)
        if initial_probe:
            initial_probe(lifecycle.sessions)
        # ada dua clock:
            # wall => timestamp log, biar cocok dgn kube dan prometheus
            # monotonic => semua decision internal exp, more like stopwatch
        wall_start, mono_start = time.time(), time.monotonic()
        # so it begins
        # ini write pertama ke requests.jsonl, output log ke terminal jg
        phase_start(0)
        def guarded(fn, *args):
            try:
                fn(*args)
            except Exception as exc:
                fail(exc)
        # ini start scheduler UE yang kirim per 200ms (5rps)
        # start 1 per UE till finished
        threads = [threading.Thread(target=guarded, args=(scheduler, i), name=f'ue-pacer-{i}') for i in range(count)]
        # ini standby sbg penutup per fase, sleep, bangun ketika fase udah dijadwalkan selesai
        # ini kirim summary jg berapa req yg dikirim, terlewat, etc
        threads += [threading.Thread(target=guarded, args=(phase_end, pi), name=f'phase-end-{pi}') for pi in range(len(phases))]
        for thread in threads:
            thread.start()
        # next phase: 2 to 7
        for pi in range(1, len(phases)):
            # sleep dan bangun tepat ketika perggantian fase, e.g., 120, 240, ...
            stop.wait(max(0, mono_start + offsets[pi] - time.monotonic()))
            # something bad happened? stop
            check()
            # ganti fase ke fase baru, announce, write ke log
            active_phase[0] = pi
            phase_start(pi)
            # pindahin UE nya lagi ke tempat baru sesuai plans
            lifecycle.reconcile(plans[pi], before_change, after_change)
            if time.monotonic() >= mono_start + offsets[pi + 1]:
                raise RuntimeError('UE transition exceeded its traffic phase duration')
        # tunggu fase terakhir selesai
        while any(thread.is_alive() for thread in threads):
            check()
            for thread in threads:
                thread.join(timeout=0.05)
        check()
    finally:
        stop.set()
        with condition:
            condition.notify_all()
        for thread in threads:
            if thread.ident is not None:
                thread.join()
        for state in states:
            if state['publisher'] is not None:
                state['publisher'].close()
