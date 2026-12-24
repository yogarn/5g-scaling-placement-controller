package policy

import (
	"math"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// kebutuhan tiap pod disamain kayak eksperimen: 0.5 core dan 256 MiB
const (
	s0ReqCPU = 0.5
	s0ReqMem = 256.0
)

var s0Requests = map[string]float64{"cpu": s0ReqCPU, "memory": s0ReqMem}

// helper, bikin 3 node an-mec tiruan: gnb-1 4 core, gnb-2 dan gnb-3 24 core
// q isinya request per node
func makeS0Nodes(q map[string]float64) []Node {
	// urutannya: nama, kapasitas (cpu, mem), yg udah kepakai beban lain (cpu, mem), jumlah pod statis
	base := []struct {
		name      string
		cpu, mem  float64
		aCPU, aM  float64
		staticPod int
	}{
		{"gnb1", 4.0, 7940, 1.01, 736, 1},
		{"gnb-2", 24.0, 31260, 3.57, 2848, 1},
		{"gnb-3", 24.0, 31260, 2.27, 1120, 1},
	}
	nodes := make([]Node, 0, len(base))
	for _, b := range base {
		nodes = append(nodes, Node{
			Name:     b.name,
			Capacity: map[string]float64{"cpu": b.cpu, "memory": b.mem},
			// yg kepakai = beban lain + pod statis
			Allocated: map[string]float64{
				"cpu":    b.aCPU + float64(b.staticPod)*s0ReqCPU,
				"memory": b.aM + float64(b.staticPod)*s0ReqMem,
			},
			CPUUtilization: 0.2,
			ArrivalRate:    q[b.name],
			TelemetryFresh: true,
			Ready:          true,
		})
	}
	return nodes
}

// helper, tambahin pod dinamis ke node tiruan, biar kapasitasnya ikut berkurang
func withDynamicPods(nodes []Node, counts map[string]int, req map[string]float64) []Node {
	out := nodes
	for name, cnt := range counts {
		for range cnt {
			out = AddNodeAllocation(out, name, req)
		}
	}
	return out
}

// helper, ubah jadi urutan gnb-1, gnb-2, gnb-3 biar gampang dibandingin
func formatCounts(counts map[string]int) [3]int {
	return [3]int{counts["gnb1"], counts["gnb-2"], counts["gnb-3"]}
}

// tempatin 9 pod satu satu, cek sebarannya ngikutin asal request
func TestStaticPlacementTableS0(t *testing.T) {
	// daftar kasus: nama, request per node, sebaran pod yg diharapkan
	// cth: request 1:22:1 harusnya jadi pod 0:8:1
	// kalau gnb-1 yg rame, mentok di 4 pod karena kapasitas
	cases := []struct {
		name string
		q    map[string]float64
		want [3]int
	}{
		{"uniform 1:1:1", map[string]float64{"gnb1": 1, "gnb-2": 1, "gnb-3": 1}, [3]int{3, 3, 3}},
		{"mobility gnb-2 1:22:1", map[string]float64{"gnb1": 1, "gnb-2": 22, "gnb-3": 1}, [3]int{0, 8, 1}},
		{"mobility gnb-3 1:1:22", map[string]float64{"gnb1": 1, "gnb-2": 1, "gnb-3": 22}, [3]int{0, 1, 8}},
		{"mobility 1:11:12", map[string]float64{"gnb1": 1, "gnb-2": 11, "gnb-3": 12}, [3]int{0, 4, 5}},
		{"hotspot gnb-1 80:10:10", map[string]float64{"gnb1": 80, "gnb-2": 10, "gnb-3": 10}, [3]int{4, 2, 3}},
		{"hotspot gnb-1 95:2.5:2.5", map[string]float64{"gnb1": 95, "gnb-2": 2.5, "gnb-3": 2.5}, [3]int{4, 2, 3}},
		{"hotspot gnb-1 50:25:25", map[string]float64{"gnb1": 50, "gnb-2": 25, "gnb-3": 25}, [3]int{4, 2, 3}},
	}
	// jalanin semua kasus di atas satu satu
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nodes := makeS0Nodes(tc.q)
			counts := make(map[string]int)
			const R = 9
			// tempatin pod satu satu sampai 9
			for step := range R {
				dest, _, err := ScoreCandidateNode(nodes, s0Requests, counts, R, 0.8, 1.0, "", nil)
				if err != nil {
					t.Fatalf("step %d ScoreCandidateNode failed: %v", step, err)
				}
				if dest == "" {
					t.Fatalf("step %d returned empty destination", step)
				}
				// catat pod nya dan kurangi sisa kapasitas node
				// biar pod berikutnya dinilai dengan kondisi terbaru
				counts[dest]++
				nodes = AddNodeAllocation(nodes, dest, s0Requests)
			}
			// cek sebaran akhirnya sesuai yg diharapkan
			if got := formatCounts(counts); got != tc.want {
				t.Fatalf("placement = %v, want %v", got, tc.want)
			}
		})
	}
}

// jalanin descheduler berulang, pod harus pindah sampai pas lalu berhenti, ga bolak-balik
func TestDeschedulerRoundTripsS0(t *testing.T) {
	// dites dengan dua batas delta: 0.05 dan 0.10
	for _, thr := range []float64{0.05, 0.10} {
		// kasus 1: pod awalnya rata 3:3:3, lalu request numpuk di gnb-2
		t.Run("mobility_333_to_180", func(t *testing.T) {
			q := map[string]float64{"gnb1": 1, "gnb-2": 22, "gnb-3": 1}
			counts := map[string]int{"gnb1": 3, "gnb-2": 3, "gnb-3": 3}
			rounds := 0
			// maksimal 10 putaran, tiap putaran maksimal 1 pod pindah
			for range 10 {
				nodes := withDynamicPods(makeS0Nodes(q), counts, s0Requests)
				cand, err := SelectDescheduleCandidate(nodes, s0Requests, counts, 0.8, 1.0, thr, nil)
				if err != nil {
					t.Fatalf("thr=%.2f round %d err: %v", thr, rounds, err)
				}
				// udah ga ada yg layak dipindah, berhenti
				if cand == nil {
					break
				}
				// anggap pod nya beneran pindah dari asal ke tujuan
				counts[cand.Source]--
				counts[cand.Destination]++
				rounds++
			}
			// batas 0.05: berhenti di 1:8:0
			// kalau delta node asal seri, yg dipilih urutan nama duluan
			want := [3]int{1, 8, 0}
			if thr == 0.10 {
				// batas 0.10: pindahan terakhir delta nya cuma 0.097, jadi berhenti di 1:7:1
				want = [3]int{1, 7, 1}
			}
			if got := formatCounts(counts); got != want {
				t.Fatalf("thr=%.2f got %v in %d rounds, want %v", thr, got, rounds, want)
			}
		})

		// kasus 2: kebalikannya, pod numpuk di gnb-2 (0:8:1), lalu request jadi rata
		t.Run("rebalance_081_to_333", func(t *testing.T) {
			q := map[string]float64{"gnb1": 10, "gnb-2": 10, "gnb-3": 10}
			counts := map[string]int{"gnb1": 0, "gnb-2": 8, "gnb-3": 1}
			rounds := 0
			// sama kayak kasus 1, ulangi sampai ga ada yg layak dipindah
			for range 10 {
				nodes := withDynamicPods(makeS0Nodes(q), counts, s0Requests)
				cand, err := SelectDescheduleCandidate(nodes, s0Requests, counts, 0.8, 1.0, thr, nil)
				if err != nil {
					t.Fatalf("thr=%.2f round %d err: %v", thr, rounds, err)
				}
				if cand == nil {
					break
				}
				counts[cand.Source]--
				counts[cand.Destination]++
				rounds++
			}
			want := [3]int{3, 3, 3}
			// harus balik ke 3:3:3, pas 5 kali pindah
			if got := formatCounts(counts); got != want || rounds != 5 {
				t.Fatalf("thr=%.2f got %v in %d rounds, want %v in 5 rounds", thr, got, rounds, want)
			}
		})
	}
}

// kalau request cuma beda sedikit antar node, ga perlu ada pod yg dipindah
func TestDeschedulerNoEvictionStable(t *testing.T) {
	// request per node dalam persen, bedanya dikit aja
	cases := []struct {
		name string
		q    map[string]float64
	}{
		{"40:28:32", map[string]float64{"gnb1": 40, "gnb-2": 28, "gnb-3": 32}},
		{"38:30:32", map[string]float64{"gnb1": 38, "gnb-2": 30, "gnb-3": 32}},
	}
	for _, tc := range cases {
		for _, thr := range []float64{0.05, 0.10} {
			t.Run(tc.name, func(t *testing.T) {
				// pod nya udah rata 3:3:3
				counts := map[string]int{"gnb1": 3, "gnb-2": 3, "gnb-3": 3}
				nodes := withDynamicPods(makeS0Nodes(tc.q), counts, s0Requests)
				cand, err := SelectDescheduleCandidate(nodes, s0Requests, counts, 0.8, 1.0, thr, nil)
				if err != nil {
					t.Fatalf("err: %v", err)
				}
				// harus kosong, artinya ga ada yg dipindah
				if cand != nil {
					t.Fatalf("thr=%.2f expected no eviction for %s at 3:3:3, got %+v", thr, tc.name, cand)
				}
			})
		}
	}
}

// cek node yg ga diizinkan dan node yg udah penuh
func TestAllowedFilterAndHotspotCapacity(t *testing.T) {
	// kasus 1: request numpuk di gnb-2, tapi yg diizinkan cuma gnb-1 dan gnb-3
	t.Run("allowed_filter_restricts_destination", func(t *testing.T) {
		q := map[string]float64{"gnb1": 1, "gnb-2": 22, "gnb-3": 1}
		nodes := makeS0Nodes(q)
		allowed := map[string]bool{"gnb1": true, "gnb-3": true}
		dest, cands, err := ScoreCandidateNode(nodes, s0Requests, map[string]int{}, 9, 0.8, 1.0, "", allowed)
		if err != nil {
			t.Fatalf("ScoreCandidateNode failed: %v", err)
		}
		// gnb-2 ga boleh jadi kandidat, walaupun skornya tertinggi
		if _, ok := cands["gnb-2"]; ok || dest == "gnb-2" {
			t.Fatalf("disallowed gnb-2 must be filtered out, dest=%q cands=%v", dest, cands)
		}
	})

	// kasus 2: 80% request di gnb-1, tapi kapasitasnya cuma muat 4 pod
	t.Run("hotspot_overflows_to_other_ANs_when_gnb1_full", func(t *testing.T) {
		q := map[string]float64{"gnb1": 80, "gnb-2": 10, "gnb-3": 10}
		nodes := makeS0Nodes(q)
		counts := make(map[string]int)
		const R = 9
		for range R {
			dest, _, err := ScoreCandidateNode(nodes, s0Requests, counts, R, 0.8, 1.0, "", nil)
			if err != nil {
				t.Fatalf("ScoreCandidateNode failed: %v", err)
			}
			counts[dest]++
			nodes = AddNodeAllocation(nodes, dest, s0Requests)
		}
		// 4 pod di gnb-1, 5 sisanya di gnb-2 dan gnb-3
		if counts["gnb1"] != 4 || counts["gnb-2"]+counts["gnb-3"] != 5 {
			t.Fatalf("unexpected hotspot counts: %v", counts)
		}
	})
}

// saturation guard cuma ngaruh di filtering, bukan scoring
func TestSaturationGuardDoesNotAffectScore(t *testing.T) {
	q := map[string]float64{"gnb1": 80, "gnb-2": 10, "gnb-3": 10}
	counts := map[string]int{"gnb1": 2, "gnb-2": 1, "gnb-3": 1}
	// dua kondisi yg sama persis, bedanya cuma cpu gnb-1
	normal := withDynamicPods(makeS0Nodes(q), counts, s0Requests)
	saturated := withDynamicPods(makeS0Nodes(q), counts, s0Requests)
	for i := range saturated {
		if saturated[i].Name == "gnb1" {
			// cpu gnb-1 dibikin 90%, di atas batas 80%
			saturated[i].CPUUtilization = 0.90
		}
	}
	// hitung skor di kedua kondisi
	scoresNormal, _, err := RankNodes(normal, s0Requests, counts, 9, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	scoresSat, _, err := RankNodes(saturated, s0Requests, counts, 9, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	// skor gnb-1 harus tetap sama
	if math.Abs(scoresNormal["gnb1"]-scoresSat["gnb1"]) > 1e-12 {
		t.Fatalf("saturation guard altered S(gnb1): normal=%.9f saturated=%.9f", scoresNormal["gnb1"], scoresSat["gnb1"])
	}
	// tapi gnb-1 yg saturated ga boleh kepilih
	dest, cands, err := ScoreCandidateNode(saturated, s0Requests, counts, 9, 0.8, 1.0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cands["gnb1"]; ok || dest == "gnb1" {
		t.Fatalf("saturated gnb1 must be filtered out of candidates, dest=%q cands=%v", dest, cands)
	}
}

// cek input yg ga biasa, harus tetap aman
func TestRankNodesEdgeCasesAndNonPositiveR(t *testing.T) {
	// kasus 1: node nya penuh, tapi pod nya ga minta resource sama sekali, jadi tetap muat
	t.Run("req_zero_both_places_on_an1", func(t *testing.T) {
		nodes := []Node{
			{Name: "an1", Capacity: map[string]float64{"cpu": 1, "memory": 1}, Allocated: map[string]float64{"cpu": 1, "memory": 1}, ArrivalRate: 10, TelemetryFresh: true, Ready: true},
		}
		scores, valid, err := RankNodes(nodes, map[string]float64{"cpu": 0, "memory": 0}, map[string]int{}, 4, 1.0)
		if err != nil || !valid {
			t.Fatalf("valid=%v err=%v", valid, err)
		}
		// semua request ada di node ini dan belum ada pod: 10/10 - 0/4 = 1
		if scores["an1"] != 1.0 {
			t.Fatalf("S(an1) = %.9f, want 1.0", scores["an1"])
		}
		dest, _, err := ScoreCandidateNode(nodes, map[string]float64{"cpu": 0, "memory": 0}, map[string]int{}, 4, 0.8, 1.0, "", nil)
		if err != nil || dest != "an1" {
			t.Fatalf("expected pod to go to an1 for Req=(0,0), got dest=%q err=%v", dest, err)
		}
	})

	// kasus 2: total replika 0 atau minus, skornya kosong dan ga error (ga bagi nol)
	t.Run("R_non_positive_returns_empty_without_panic", func(t *testing.T) {
		nodes := makeS0Nodes(map[string]float64{"gnb1": 10, "gnb-2": 10, "gnb-3": 10})
		for _, r := range []int{0, -3} {
			scores, valid, err := RankNodes(nodes, s0Requests, map[string]int{}, r, 1.0)
			if err != nil || valid || len(scores) != 0 {
				t.Fatalf("R=%d got scores=%v valid=%v err=%v, want empty/false/nil", r, scores, valid, err)
			}
		}
	})
}

// kalau data request ga layak dipakai:
// scheduler tetap jalan dan ratain pod, descheduler ga ngapa-ngapain
func TestInvalidTelemetryFallbackAndDeschedulerNoop(t *testing.T) {
	// kasus 1: data request semua node stale
	t.Run("total_missing_telemetry_spreads_1_1_1", func(t *testing.T) {
		nodes := makeS0Nodes(map[string]float64{})
		for i := range nodes {
			nodes[i].TelemetryFresh = false
		}
		counts := make(map[string]int)
		// tempatin 3 pod, harus kesebar 1:1:1
		for range 3 {
			dest, _, err := ScoreCandidateNode(nodes, s0Requests, counts, 3, 0.8, 1.0, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			counts[dest]++
			nodes = AddNodeAllocation(nodes, dest, s0Requests)
		}
		if got := formatCounts(counts); got != [3]int{1, 1, 1} {
			t.Fatalf("initial placement without telemetry = %v, want [1 1 1]", got)
		}
		// descheduler ga boleh mindahin apa-apa
		cand, err := SelectDescheduleCandidate(nodes, s0Requests, counts, 0.8, 1.0, 0.05, nil)
		if err != nil || cand != nil {
			t.Fatalf("expected descheduler noop on missing telemetry, got cand=%+v err=%v", cand, err)
		}
	})

	// kasus 2: cuma data gnb-1 yg stale
	// satu node aja stale, data request semua node ga dipakai
	t.Run("partial_missing_0_50_50_places_on_an1_via_neg_r_over_R", func(t *testing.T) {
		nodes := makeS0Nodes(map[string]float64{"gnb1": 0, "gnb-2": 50, "gnb-3": 50})
		for i := range nodes {
			if nodes[i].Name == "gnb1" {
				nodes[i].TelemetryFresh = false
			}
		}
		// gnb-1 belum punya pod, gnb-2 dan gnb-3 udah 1
		counts := map[string]int{"gnb1": 0, "gnb-2": 1, "gnb-3": 1}
		nodes = withDynamicPods(nodes, counts, s0Requests)
		dest, cands, err := ScoreCandidateNode(nodes, s0Requests, counts, 3, 0.8, 1.0, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		// pod masuk ke gnb-1 karena pod nya paling sedikit, bukan karena request
		if dest != "gnb1" {
			t.Fatalf("expected pod to go to gnb1 via -r_i/R, got %q (cands=%v)", dest, cands)
		}
		// descheduler tetap diam
		cand, err := SelectDescheduleCandidate(nodes, s0Requests, counts, 0.8, 1.0, 0.05, nil)
		if err != nil || cand != nil {
			t.Fatalf("expected descheduler noop on partial telemetry, got cand=%+v err=%v", cand, err)
		}
	})

	// kasus 3: datanya fresh, tapi total request cuma 0.2 rps, di bawah batas 1 rps
	t.Run("below_q_min_0_0p2_0_places_on_an1_via_neg_r_over_R", func(t *testing.T) {
		nodes := makeS0Nodes(map[string]float64{"gnb1": 0, "gnb-2": 0.2, "gnb-3": 0})
		counts := map[string]int{"gnb1": 0, "gnb-2": 1, "gnb-3": 1}
		nodes = withDynamicPods(nodes, counts, s0Requests)
		dest, cands, err := ScoreCandidateNode(nodes, s0Requests, counts, 3, 0.8, 1.0, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		// hasilnya sama kayak kasus 2, pod ke gnb-1
		if dest != "gnb1" {
			t.Fatalf("expected pod to go to gnb1 via -r_i/R when sum(q) < q_min, got %q (cands=%v)", dest, cands)
		}
		// descheduler tetap diam
		cand, err := SelectDescheduleCandidate(nodes, s0Requests, counts, 0.8, 1.0, 0.05, nil)
		if err != nil || cand != nil {
			t.Fatalf("expected descheduler noop when sum(q) < q_min, got cand=%+v err=%v", cand, err)
		}
	})
}

// node yg ga layak tetap diskor, tapi ga boleh dipilih
func TestRankNodesScoresInfeasibleNodes(t *testing.T) {
	q := map[string]float64{"gnb1": 80, "gnb-2": 10, "gnb-3": 10}
	nodes := makeS0Nodes(q)
	for i := range nodes {
		if nodes[i].Name == "gnb1" {
			// gnb-1 dibikin ga ready
			nodes[i].Ready = false
		}
		if nodes[i].Name == "gnb-2" {
			// gnb-2 dibikin saturated
			nodes[i].CPUUtilization = 0.95
		}
	}
	// ketiga node harus tetap punya skor
	scores, valid, err := RankNodes(nodes, s0Requests, map[string]int{}, 9, 1.0)
	if err != nil || !valid {
		t.Fatalf("valid=%v err=%v", valid, err)
	}
	for _, name := range []string{"gnb1", "gnb-2", "gnb-3"} {
		if _, ok := scores[name]; !ok {
			t.Fatalf("expected RankNodes to score infeasible node %q, got %v", name, scores)
		}
	}
	// tapi yg lolos filtering cuma gnb-3
	dest, cands, err := ScoreCandidateNode(nodes, s0Requests, map[string]int{}, 9, 0.8, 1.0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cands["gnb1"]; ok {
		t.Fatalf("not-Ready gnb1 must not be in feasible candidates")
	}
	if _, ok := cands["gnb-2"]; ok {
		t.Fatalf("saturated gnb-2 must not be in feasible candidates")
	}
	if dest != "gnb-3" {
		t.Fatalf("expected gnb-3 as only feasible node, got %q", dest)
	}
}

// node asal yg saturated tetap bisa dikeluarin pod nya
func TestDeschedulerSaturatedSource(t *testing.T) {
	// request udah pindah ke gnb-3, tapi 8 pod masih di gnb-2
	q := map[string]float64{"gnb1": 1, "gnb-2": 1, "gnb-3": 22}
	counts := map[string]int{"gnb1": 0, "gnb-2": 8, "gnb-3": 1}
	nodes := withDynamicPods(makeS0Nodes(q), counts, s0Requests)
	for i := range nodes {
		if nodes[i].Name == "gnb-2" {
			// cpu gnb-2 90%, jadi gnb-2 ga lolos filtering
			nodes[i].CPUUtilization = 0.90
		}
	}
	cand, err := SelectDescheduleCandidate(nodes, s0Requests, counts, 0.8, 1.0, 0.05, nil)
	if err != nil {
		t.Fatal(err)
	}
	// pod gnb-2 tetap harus dipindah ke gnb-3
	if cand == nil || cand.Source != "gnb-2" || cand.Destination != "gnb-3" {
		t.Fatalf("expected eviction gnb-2 -> gnb-3 when gnb-2 is saturated, got %+v", cand)
	}
}

// kasus yg sama dites dengan dua batas delta
func TestDeschedulerMinImprovementThreshold(t *testing.T) {
	// request 1:22:1 dan pod 1:7:1
	// kalau 1 pod gnb-1 dipindah ke gnb-2, delta nya 7/72 = 0.097
	nodes := []Node{
		{Name: "gnb-1", Capacity: map[string]float64{"cpu": 4, "memory": 7940}, Allocated: map[string]float64{"cpu": 1.51, "memory": 992}, CPUUtilization: 0.2, ArrivalRate: 1, TelemetryFresh: true, Ready: true},
		{Name: "gnb-2", Capacity: map[string]float64{"cpu": 24, "memory": 31260}, Allocated: map[string]float64{"cpu": 4.07, "memory": 3104}, CPUUtilization: 0.2, ArrivalRate: 22, TelemetryFresh: true, Ready: true},
		{Name: "gnb-3", Capacity: map[string]float64{"cpu": 24, "memory": 31260}, Allocated: map[string]float64{"cpu": 2.77, "memory": 1376}, CPUUtilization: 0.2, ArrivalRate: 1, TelemetryFresh: true, Ready: true},
	}
	counts := map[string]int{"gnb-1": 1, "gnb-2": 7, "gnb-3": 1}
	nodes = withDynamicPods(nodes, counts, s0Requests)

	// batas 0.05: delta nya cukup, pod dipindah dari gnb-1 ke gnb-2
	cand05, err := SelectDescheduleCandidate(nodes, s0Requests, counts, 0.8, 1.0, 0.05, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cand05 == nil || cand05.Source != "gnb-1" || cand05.Destination != "gnb-2" {
		t.Fatalf("at 0.05 expected gnb-1 -> gnb-2, got %+v", cand05)
	}
	// cek juga angka delta nya
	if math.Abs(cand05.Delta-7.0/72.0) > 1e-9 {
		t.Fatalf("delta = %.9f, want %.9f", cand05.Delta, 7.0/72.0)
	}

	// batas 0.10: delta nya kurang, ga ada yg dipindah
	cand10, err := SelectDescheduleCandidate(nodes, s0Requests, counts, 0.8, 1.0, 0.10, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cand10 != nil {
		t.Fatalf("at 0.10 expected nil, got %+v", cand10)
	}
}

// kalau skor seri: pilih sisa cpu terbesar, kalau masih seri urut nama
func TestSchedulerTieBreakFreeCPUThenName(t *testing.T) {
	// kasus 1: request rata dan pod udah rata, tinggal 1 pod lagi. skor semua node seri
	t.Run("uniform_1_1_1_remainder_avoids_4core_gnb1", func(t *testing.T) {
		q := map[string]float64{"gnb1": 10, "gnb-2": 10, "gnb-3": 10}
		for _, R := range []int{4, 7, 10} {
			per := R / 3
			counts := map[string]int{"gnb1": per, "gnb-2": per, "gnb-3": per}
			nodes := withDynamicPods(makeS0Nodes(q), counts, s0Requests)
			dest, _, err := ScoreCandidateNode(nodes, s0Requests, counts, R, 0.8, 1.0, "", nil)
			if err != nil {
				t.Fatalf("R=%d err: %v", R, err)
			}
			// ga boleh ke gnb-1 yg cuma 4 core
			if dest == "gnb1" {
				t.Fatalf("R=%d remainder pod must not fall to 4-core gnb1 by name, got %q", R, dest)
			}
			// harus ke gnb-3, sisa cpu nya paling besar
			if dest != "gnb-3" {
				t.Fatalf("R=%d expected highest-FreeCPU gnb-3, got %q", R, dest)
			}
		}
	})

	// kasus 2: skor dan sisa cpu nya sama persis, jadi urut nama: gnb-2
	t.Run("equal_free_cpu_breaks_tie_by_name_asc", func(t *testing.T) {
		nodes := []Node{
			{Name: "gnb-3", Capacity: map[string]float64{"cpu": 24, "memory": 32000}, Allocated: map[string]float64{"cpu": 4, "memory": 4000}, CPUUtilization: 0.2, ArrivalRate: 10, TelemetryFresh: true, Ready: true},
			{Name: "gnb-2", Capacity: map[string]float64{"cpu": 24, "memory": 32000}, Allocated: map[string]float64{"cpu": 4, "memory": 4000}, CPUUtilization: 0.2, ArrivalRate: 10, TelemetryFresh: true, Ready: true},
		}
		dest, _, err := ScoreCandidateNode(nodes, s0Requests, map[string]int{}, 3, 0.8, 1.0, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if dest != "gnb-2" {
			t.Fatalf("equal FreeCPU tie-break = %q, want gnb-2", dest)
		}
	})
}

// cek hitungan kebutuhan pod dan pencocokan label
func TestPodRequestsAndSelectorMatches(t *testing.T) {
	// pod tiruan: container 0.5 core, init container 2 core, overhead 0.1 core
	spec := corev1.PodSpec{
		Containers: []corev1.Container{
			{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("500m"),
				corev1.ResourceMemory: resource.MustParse("1Gi"),
			}}},
		},
		InitContainers: []corev1.Container{
			{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{
				corev1.ResourceCPU: resource.MustParse("2"),
			}}},
		},
		Overhead: corev1.ResourceList{
			corev1.ResourceCPU: resource.MustParse("100m"),
		},
	}
	reqs, err := PodRequests(spec)
	if err != nil {
		t.Fatalf("PodRequests failed: %v", err)
	}
	// init container jalan duluan sebelum container utama, jadi diambil yg terbesar
	// max(0.5, 2) + 0.1 = 2.1 core, sama kayak aturan kubernetes
	if math.Abs(reqs["cpu"]-2.1) > 1e-6 {
		t.Fatalf("cpu = %v, want 2.1", reqs["cpu"])
	}

	// selector nya: app harus pedestrian, tier harus edge atau core
	sel := &metav1.LabelSelector{
		MatchLabels: map[string]string{"app": "pedestrian"},
		MatchExpressions: []metav1.LabelSelectorRequirement{
			{Key: "tier", Operator: metav1.LabelSelectorOpIn, Values: []string{"edge", "core"}},
		},
	}
	// labelnya cocok semua
	ok, err := SelectorMatches(sel, map[string]string{"app": "pedestrian", "tier": "edge"})
	if err != nil || !ok {
		t.Fatalf("expected selector match, ok=%v err=%v", ok, err)
	}
	// app nya beda, jadi ga cocok
	ok, err = SelectorMatches(sel, map[string]string{"app": "other", "tier": "edge"})
	if err != nil || ok {
		t.Fatalf("expected selector mismatch, ok=%v err=%v", ok, err)
	}
}

// cek constraint node: nodeSelector, nodeAffinity, dan taint
func TestPodFitsNodeConstraints(t *testing.T) {
	// node edge, dikasih taint jadi cuma pod yg punya toleration boleh masuk
	nodeA := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "edge-1",
			Labels: map[string]string{"zone": "mec-a", "kubernetes.io/hostname": "edge-1"},
		},
		Spec: corev1.NodeSpec{
			Taints: []corev1.Taint{
				{Key: "dedicated", Value: "gpu", Effect: corev1.TaintEffectNoSchedule},
			},
		},
	}
	// node core, tanpa taint
	nodeB := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "core-1",
			Labels: map[string]string{"zone": "core", "kubernetes.io/hostname": "core-1"},
		},
	}

	// pod nya minta zone mec-a, nama node edge-1 atau core-1, dan punya toleration
	spec := corev1.PodSpec{
		NodeSelector: map[string]string{"zone": "mec-a"},
		Affinity: &corev1.Affinity{
			NodeAffinity: &corev1.NodeAffinity{
				RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
					NodeSelectorTerms: []corev1.NodeSelectorTerm{
						{
							MatchFields: []corev1.NodeSelectorRequirement{
								{Key: "metadata.name", Operator: corev1.NodeSelectorOpIn, Values: []string{"edge-1", "core-1"}},
							},
						},
					},
				},
			},
		},
		Tolerations: []corev1.Toleration{
			{Key: "dedicated", Operator: corev1.TolerationOpEqual, Value: "gpu", Effect: corev1.TaintEffectNoSchedule},
		},
	}

	// nodeA cocok semua
	if ok, err := PodFitsNodeConstraints(spec, nodeA); err != nil || !ok {
		t.Fatalf("expected nodeA to fit, ok=%v err=%v", ok, err)
	}
	// nodeB ditolak karena zone nya beda
	if ok, err := PodFitsNodeConstraints(spec, nodeB); err != nil || ok {
		t.Fatalf("expected nodeB to be rejected by nodeSelector, ok=%v err=%v", ok, err)
	}

	// toleration dihapus, nodeA jadi nolak karena taint
	noTolSpec := spec
	noTolSpec.Tolerations = nil
	if ok, err := PodFitsNodeConstraints(noTolSpec, nodeA); err != nil || ok {
		t.Fatalf("expected untolerated taint to reject nodeA, ok=%v err=%v", ok, err)
	}

	// pakai podAntiAffinity, ga didukung, jadi harus error
	badSpec := corev1.PodSpec{
		Affinity: &corev1.Affinity{
			PodAntiAffinity: &corev1.PodAntiAffinity{
				RequiredDuringSchedulingIgnoredDuringExecution: []corev1.PodAffinityTerm{{TopologyKey: "kubernetes.io/hostname"}},
			},
		},
	}
	if _, err := PodFitsNodeConstraints(badSpec, nodeA); err == nil {
		t.Fatalf("expected error for unsupported podAntiAffinity")
	}

	// aturan affinity nya kosong, artinya ga cocok sama node manapun
	emptyTermSpec := corev1.PodSpec{
		Affinity: &corev1.Affinity{
			NodeAffinity: &corev1.NodeAffinity{
				RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
					NodeSelectorTerms: []corev1.NodeSelectorTerm{{}},
				},
			},
		},
	}
	if ok, err := PodFitsNodeConstraints(emptyTermSpec, nodeA); err != nil || ok {
		t.Fatalf("expected empty nodeSelectorTerm to match no nodes, ok=%v err=%v", ok, err)
	}

	// satu aturan kosong, satu lagi nyebut edge-1
	// yg kosong diabaikan, jadi cuma edge-1 (nodeA) yg cocok
	mixedTermSpec := corev1.PodSpec{
		Tolerations: spec.Tolerations,
		Affinity: &corev1.Affinity{
			NodeAffinity: &corev1.NodeAffinity{
				RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
					NodeSelectorTerms: []corev1.NodeSelectorTerm{
						{},
						{
							MatchFields: []corev1.NodeSelectorRequirement{
								{Key: "metadata.name", Operator: corev1.NodeSelectorOpIn, Values: []string{"edge-1"}},
							},
						},
					},
				},
			},
		},
	}
	if ok, err := PodFitsNodeConstraints(mixedTermSpec, nodeA); err != nil || !ok {
		t.Fatalf("expected mixed nodeSelectorTerms to match edge-1, ok=%v err=%v", ok, err)
	}
	if ok, err := PodFitsNodeConstraints(mixedTermSpec, nodeB); err != nil || ok {
		t.Fatalf("expected mixed nodeSelectorTerms to reject core-1, ok=%v err=%v", ok, err)
	}
}
