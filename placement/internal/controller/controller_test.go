package controller

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/yogarn/5g-kubernetes-mec-controller/placement/internal/config"
)

// prometheus tiruan, isi cpu dan request per node ditentuin sendiri di tiap test
type fakeTelemetry struct {
	cpu     map[string]float64
	traffic map[string]float64
	stale   map[string]bool
	err     error
}

// tiruan query cpu, kalau ada node yg datanya ga ada langsung error
func (f *fakeTelemetry) PerNode(_ context.Context, expr string, expectedNodes []string) (map[string]float64, error) {
	if f.err != nil {
		return nil, f.err
	}
	src := f.traffic
	if expr == "cpu" {
		src = f.cpu
	}
	out := make(map[string]float64, len(expectedNodes))
	for _, n := range expectedNodes {
		v, ok := src[n]
		if !ok {
			return nil, fmt.Errorf("missing node %s", n)
		}
		out[n] = v
	}
	return out, nil
}

// tiruan query request, node yg stale atau ga ada datanya dilewati aja
func (f *fakeTelemetry) PerNodeOptional(_ context.Context, _, _ string, expectedNodes []string, _ float64) (map[string]float64, map[string]bool, error) {
	if f.err != nil {
		return nil, nil, f.err
	}
	vals := make(map[string]float64, len(expectedNodes))
	fresh := make(map[string]bool, len(expectedNodes))
	for _, n := range expectedNodes {
		if f.stale[n] {
			continue
		}
		if v, ok := f.traffic[n]; ok {
			vals[n] = v
			fresh[n] = true
		}
	}
	return vals, fresh, nil
}

// helper, bikin node tiruan yg udah ready
func makeTestNode(name, cpuCap, memCap string) *corev1.Node {
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Status: corev1.NodeStatus{
			Allocatable: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse(cpuCap),
				corev1.ResourceMemory: resource.MustParse(memCap),
			},
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
			},
		},
	}
}

// helper, bikin pod tiruan
// node dikosongin kalau pod nya masih pending
func makeTestPod(name, uid, node, scheduler string, ready bool, cpuReq, memReq string) *corev1.Pod {
	status := corev1.ConditionFalse
	if ready {
		status = corev1.ConditionTrue
	}
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: "services",
			UID:       types.UID(uid),
			Labels:    map[string]string{"app": "pedestrian"},
		},
		Spec: corev1.PodSpec{
			NodeName:      node,
			SchedulerName: scheduler,
			Containers: []corev1.Container{
				{
					Name: "app",
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceCPU:    resource.MustParse(cpuReq),
							corev1.ResourceMemory: resource.MustParse(memReq),
						},
					},
				},
			},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			Conditions: []corev1.PodCondition{
				{Type: corev1.PodReady, Status: status},
			},
		},
	}
}

// helper, bikin deployment tiruan yg pakai scheduler ini
func makeTestDeployment(replicas int32) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "pedestrian", Namespace: "services"},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "pedestrian"}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "pedestrian"}},
				Spec: corev1.PodSpec{
					SchedulerName: "mec-placement-scheduler",
					Containers: []corev1.Container{
						{
							Name: "app",
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("1"),
									corev1.ResourceMemory: resource.MustParse("1Gi"),
								},
							},
						},
					},
				},
			},
		},
	}
}

// helper, config untuk test, isinya 2 node: a dan b
func testSettings() *config.Settings {
	return &config.Settings{
		Mode:                      "mobility-aware",
		Mutate:                    true,
		EligibleNodes:             []string{"a", "b"},
		CPUUtilizationQuery:       "cpu",
		MobilityQuery:             "traffic",
		MobilityAgeQuery:          "traffic_age",
		CPUSaturation:             0.8,
		QMin:                      1.0,
		MinImprovement:            0.05,
		TelemetryMaxAgeSeconds:    15.0,
		DescheduleIntervalSeconds: 120,
		SchedulerName:             "mec-placement-scheduler",
		SchedulerIntervalSeconds:  1,
	}
}

// pod udah di-bind tapi node name nya belum kelihatan di kubernetes
// ga boleh di-bind dua kali, dan resource nya tetap dihitung kepakai
func TestSchedulerBindingInFlightDeduplicationAndCapacity(t *testing.T) {
	// 3 pod: app-0 masih pending, app-default punya default scheduler, app-bound udah jalan di node a
	pod0 := makeTestPod("app-0", "uid-0", "", "mec-placement-scheduler", false, "2", "2Gi")
	podDefault := makeTestPod("app-default", "uid-def", "", "default-scheduler", false, "1", "1Gi")
	podBound := makeTestPod("app-bound", "uid-bound", "a", "mec-placement-scheduler", true, "1", "1Gi")

	// node a 4 core, node b 2 core
	client := fake.NewSimpleClientset(
		makeTestNode("a", "4", "4Gi"),
		makeTestNode("b", "2", "4Gi"),
		makeTestDeployment(3),
		pod0, podDefault, podBound,
	)
	var bindings []*corev1.Binding
	// cegat binding: dicatat dan dianggap berhasil, tapi node name di pod sengaja ga diubah
	client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetSubresource() == "binding" {
			ca := action.(k8stesting.CreateAction)
			bindings = append(bindings, ca.GetObject().(*corev1.Binding))
			return true, ca.GetObject(), nil
		}
		return false, nil, nil
	})

	// 90% request ada di node b
	prom := &fakeTelemetry{
		cpu:     map[string]float64{"a": 0.2, "b": 0.2},
		traffic: map[string]float64{"a": 1.0, "b": 9.0},
	}
	ctrl := NewController(testSettings(), client, prom, "services", "pedestrian")
	var logs bytes.Buffer
	ctrl.Logger = log.New(&logs, "", 0)

	ctx := context.Background()
	// putaran 1: cuma app-0 yg ditempatkan, ke node b
	res, err := ctrl.ReconcileScheduler(ctx)
	if err != nil {
		t.Fatalf("ReconcileScheduler failed: %v", err)
	}
	if len(res) != 1 || res[0] != (BoundPodResult{Pod: "app-0", Node: "b"}) {
		t.Fatalf("unexpected bound results: %+v", res)
	}

	// cek waktu tiap tahap kecatat di log
	for _, operation := range []string{"scheduler_snapshot", "scheduler_score", "scheduler_bind"} {
		if !strings.Contains(logs.String(), "decision timing operation="+operation+" duration_ms=") {
			t.Fatalf("missing monotonic stage timer %s in %s", operation, logs.String())
		}
	}

	// putaran 2: app-1 datang, padahal node name app-0 belum kelihatan
	// node b cuma 2 core dan udah dipesan app-0, jadi app-1 harus ke node a
	pod1 := makeTestPod("app-1", "uid-1", "", "mec-placement-scheduler", false, "2", "2Gi")
	if _, err := client.CoreV1().Pods("services").Create(ctx, pod1, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	res2, err := ctrl.ReconcileScheduler(ctx)
	if err != nil {
		t.Fatalf("second ReconcileScheduler failed: %v", err)
	}
	if len(res2) != 1 || res2[0] != (BoundPodResult{Pod: "app-1", Node: "a"}) {
		t.Fatalf("expected app-1 bound to a, got %+v", res2)
	}
	// totalnya 2 binding, artinya app-0 ga di-bind dua kali
	if len(bindings) != 2 {
		t.Fatalf("expected 2 bindings total (no duplicate bind), got %d", len(bindings))
	}

	// putaran 3: node name app-0 akhirnya kelihatan, temporary record nya harus kehapus
	pod0.Spec.NodeName = "b"
	if _, err := client.CoreV1().Pods("services").Update(ctx, pod0, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl.ReconcileScheduler(ctx); err != nil {
		t.Fatal(err)
	}
	if _, stillInFlight := ctrl.inFlightBindings["uid-0"]; stillInFlight {
		t.Fatalf("expected uid-0 to be pruned from inFlightBindings once nodeName is set")
	}
}

// 13 pod dibuat sekaligus atau bertahap, sebaran akhirnya harus sama
func TestSchedulerPlacementIsIndependentOfCreationBatch(t *testing.T) {
	// ada 2 skenario:
	// {13} artinya 13 pod dibuat sekaligus
	// {2, 11} artinya bertahap, 2 pod dulu, lalu 11 pod
	for _, batchSizes := range [][]int{{13}, {2, 11}} {
		t.Run(fmt.Sprint(batchSizes), func(t *testing.T) {
			ctx := context.Background()
			// 3 node yg sama persis, kapasitasnya gede biar ga penuh, target 13 replika
			client := fake.NewSimpleClientset(
				makeTestNode("a", "100", "100Gi"),
				makeTestNode("b", "100", "100Gi"),
				makeTestNode("c", "100", "100Gi"),
				makeTestDeployment(13),
			)
			// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
			client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
				if action.GetSubresource() == "binding" {
					return true, action.(k8stesting.CreateAction).GetObject(), nil
				}
				return false, nil, nil
			})
			settings := testSettings()
			settings.EligibleNodes = []string{"a", "b", "c"}
			// cpu dan request rata di semua node
			prom := &fakeTelemetry{
				cpu:     map[string]float64{"a": 0.2, "b": 0.2, "c": 0.2},
				traffic: map[string]float64{"a": 1, "b": 1, "c": 1},
			}
			ctrl := NewController(settings, client, prom, "services", "pedestrian")
			podClient := client.CoreV1().Pods("services")
			index := 0
			// buat ngitung jumlah pod di tiap node
			counts := make(map[string]int)
			// skenario sekaligus: loop ini jalan 1 kali (size = 13)
			// skenario bertahap: loop ini jalan 2 kali (size = 2, lalu size = 11)
			for _, size := range batchSizes {
				// bikin pod pending sebanyak size
				for range size {
					name := fmt.Sprintf("app-%02d", index)
					pod := makeTestPod(name, name, "", settings.SchedulerName, false, "1", "1Gi")
					if _, err := podClient.Create(ctx, pod, metav1.CreateOptions{}); err != nil {
						t.Fatal(err)
					}
					index++
				}
				// jalanin scheduler, semua pod yg baru dibuat harus dapat node
				bound, err := ctrl.ReconcileScheduler(ctx)
				if err != nil || len(bound) != size {
					t.Fatalf("bound %d pods, want %d: %v", len(bound), size, err)
				}
				// catat pod nya masuk ke node mana
				for _, result := range bound {
					counts[result.Node]++
				}
				// cuma 1 pod yg node name nya di-update di kubernetes
				// sisanya sengaja dibiarin, jadi scheduler cuma tahu dari temporary record
				pod, err := podClient.Get(ctx, bound[0].Pod, metav1.GetOptions{})
				if err != nil {
					t.Fatal(err)
				}
				pod.Spec.NodeName = bound[0].Node
				if _, err := podClient.Update(ctx, pod, metav1.UpdateOptions{}); err != nil {
					t.Fatal(err)
				}
			}
			// 13 pod dibagi 3 node = 5, 4, 4. harus sama di kedua skenario
			// node a dapat lebih karena kalau seri urut nama
			if counts["a"] != 5 || counts["b"] != 4 || counts["c"] != 4 {
				t.Fatalf("expected 5/4/4 managed replicas, got %v", counts)
			}
		})
	}
}

// cek alur eviction dari ditolak, berhasil, sampai pod penggantinya ditempatkan
func TestDeschedulerEvictionAndPostEvictionRescoringAndPDBRejection(t *testing.T) {
	// 1 pod jalan di node a
	pod0 := makeTestPod("app-0", "uid-0", "a", "mec-placement-scheduler", true, "1", "1Gi")
	client := fake.NewSimpleClientset(
		makeTestNode("a", "4", "4Gi"),
		makeTestNode("b", "4", "4Gi"),
		makeTestDeployment(1),
		pod0,
	)

	// pdbBlock = true artinya eviction bakal ditolak kubernetes
	pdbBlock := true
	var evicted []string
	var bindings []*corev1.Binding
	// cegat eviction dan binding, sekalian dicatat
	client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		ca := action.(k8stesting.CreateAction)
		if action.GetSubresource() == "eviction" {
			if pdbBlock {
				return true, nil, apierrors.NewTooManyRequests("Cannot evict pod as it would violate PodDisruptionBudget", 1)
			}
			evicted = append(evicted, ca.GetObject().(metav1.Object).GetName())
			return true, ca.GetObject(), nil
		}
		if action.GetSubresource() == "binding" {
			bindings = append(bindings, ca.GetObject().(*corev1.Binding))
			return true, ca.GetObject(), nil
		}
		return false, nil, nil
	})

	// semua request ada di node b, jadi pod nya harusnya dipindah
	prom := &fakeTelemetry{
		cpu:     map[string]float64{"a": 0.2, "b": 0.2},
		traffic: map[string]float64{"a": 0.0, "b": 10.0},
	}
	// jam tiruan, biar ga perlu nunggu beneran
	now := time.Unix(1000, 0)
	ctrl := NewController(testSettings(), client, prom, "services", "pedestrian")
	ctrl.Now = func() time.Time { return now }
	var logs bytes.Buffer
	ctrl.Logger = log.New(&logs, "", 0)

	ctx := context.Background()
	// tahap 1: eviction ditolak, ga boleh error, cuma dicatat di log
	cand, err := ctrl.ReconcileDescheduler(ctx)
	if err != nil || cand != nil {
		t.Fatalf("expected clean PDB rejection, cand=%+v err=%v", cand, err)
	}
	if !strings.Contains(logs.String(), "pdb-or-rate-limit") {
		t.Fatalf("expected PDB log, got:\n%s", logs.String())
	}

	// tahap 2: eviction dibolehin
	// jam dimajuin 121 detik karena interval di test ini 120 detik
	pdbBlock = false
	now = now.Add(121 * time.Second)
	cand, err = ctrl.ReconcileDescheduler(ctx)
	if err != nil || cand == nil || cand.Source != "a" || cand.Destination != "b" {
		t.Fatalf("expected eviction from a (candidate b), got %+v err=%v", cand, err)
	}
	if len(evicted) != 1 || evicted[0] != "app-0" {
		t.Fatalf("expected app-0 evicted, got %v", evicted)
	}

	// deployment cuma boleh dibaca, ga boleh diubah (jumlah replika urusan hpa)
	for _, a := range client.Actions() {
		if a.GetResource().Resource == "deployments" && a.GetVerb() != "get" && a.GetVerb() != "list" {
			t.Fatalf("controller must not mutate Deployment, got %s", a.GetVerb())
		}
	}

	// tahap 3: pod lama hilang dan penggantinya dibuat
	// di cluster asli ini kerjaan replicaset
	if err := client.CoreV1().Pods("services").Delete(ctx, "app-0", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	replacement := makeTestPod("app-1", "uid-1", "", "mec-placement-scheduler", false, "1", "1Gi")
	if _, err := client.CoreV1().Pods("services").Create(ctx, replacement, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	// request nya pindah ke node a
	prom.traffic = map[string]float64{"a": 9.0, "b": 1.0}
	// pengganti harus ke node a ngikutin request terbaru
	// bukan ke node b kayak perkiraan descheduler tadi
	bound, err := ctrl.ReconcileScheduler(ctx)
	if err != nil || len(bound) != 1 || bound[0] != (BoundPodResult{Pod: "app-1", Node: "a"}) {
		t.Fatalf("expected replacement re-scored to node a, got %+v err=%v", bound, err)
	}
}

// kalau binding gagal, ga crash dan ga nyimpen temporary record
// setelah controller restart, pod nya tetap bisa ditempatkan
func TestRestartAndBindingConflictRecovery(t *testing.T) {
	// app-0 udah makan semua cpu node b (2 core), app-1 masih pending
	boundOnB := makeTestPod("app-0", "uid-0", "b", "mec-placement-scheduler", true, "2", "2Gi")
	pending := makeTestPod("app-1", "uid-1", "", "mec-placement-scheduler", false, "2", "2Gi")
	client := fake.NewSimpleClientset(
		makeTestNode("a", "4", "4Gi"),
		makeTestNode("b", "2", "4Gi"),
		makeTestDeployment(2),
		boundOnB, pending,
	)

	// conflict = true artinya binding dibalas error 409
	conflict := true
	// cegat binding, dibikin gagal atau berhasil tergantung nilai conflict
	client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetSubresource() == "binding" {
			if conflict {
				return true, nil, apierrors.NewConflict(schema.GroupResource{Resource: "pods"}, "app-1", fmt.Errorf("already bound"))
			}
			ca := action.(k8stesting.CreateAction)
			return true, ca.GetObject(), nil
		}
		return false, nil, nil
	})

	// 90% request ada di node b
	prom := &fakeTelemetry{
		cpu:     map[string]float64{"a": 0.2, "b": 0.2},
		traffic: map[string]float64{"a": 1.0, "b": 9.0},
	}
	ctrl := NewController(testSettings(), client, prom, "services", "pedestrian")
	ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)

	ctx := context.Background()
	// putaran 1: binding gagal, hasilnya kosong dan ga crash
	res, err := ctrl.ReconcileScheduler(ctx)
	if err != nil || len(res) != 0 {
		t.Fatalf("expected empty result on 409 conflict without crash, got %+v err=%v", res, err)
	}
	// temporary record harus kosong, karena binding nya ga jadi
	if len(ctrl.inFlightBindings) != 0 {
		t.Fatalf("expected no stale inFlightBindings on failed bind")
	}

	// putaran 2: binding udah normal, controller dibikin baru kayak habis restart
	conflict = false
	restarted := NewController(testSettings(), client, prom, "services", "pedestrian")
	restarted.Logger = log.New(&bytes.Buffer{}, "", 0)
	// node b udah penuh, jadi app-1 ke node a
	res, err = restarted.ReconcileScheduler(ctx)
	if err != nil || len(res) != 1 || res[0] != (BoundPodResult{Pod: "app-1", Node: "a"}) {
		t.Fatalf("expected restarted controller to bind app-1 to a, got %+v err=%v", res, err)
	}
}

// pod cuma boleh di node a, padahal semua request ada di node b
func TestSchedulerAndDeschedulerEnforceNodeConstraints(t *testing.T) {
	// dua node yg sama besar
	nodeA := makeTestNode("a", "4", "4Gi")
	nodeB := makeTestNode("b", "4", "4Gi")
	nodeB.Labels = map[string]string{"pool": "restricted"}

	dep := makeTestDeployment(1)
	// nodeAffinity: cuma boleh di node a
	dep.Spec.Template.Spec.Affinity = &corev1.Affinity{
		NodeAffinity: &corev1.NodeAffinity{
			RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
				NodeSelectorTerms: []corev1.NodeSelectorTerm{
					{
						MatchFields: []corev1.NodeSelectorRequirement{
							{Key: "metadata.name", Operator: corev1.NodeSelectorOpIn, Values: []string{"a"}},
						},
					},
				},
			},
		},
	}

	// pod pending dengan aturan yg sama
	pending := makeTestPod("app-1", "uid-1", "", "mec-placement-scheduler", false, "1", "1Gi")
	pending.Spec.Affinity = dep.Spec.Template.Spec.Affinity.DeepCopy()

	client := fake.NewSimpleClientset(nodeA, nodeB, dep, pending)
	var bindings []*corev1.Binding
	// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
	client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetSubresource() == "binding" {
			ca := action.(k8stesting.CreateAction)
			bindings = append(bindings, ca.GetObject().(*corev1.Binding))
			return true, ca.GetObject(), nil
		}
		return false, nil, nil
	})

	// kalau ga ada nodeAffinity, node b yg bakal kepilih
	prom := &fakeTelemetry{
		cpu:     map[string]float64{"a": 0.2, "b": 0.2},
		traffic: map[string]float64{"a": 0.0, "b": 10.0},
	}
	ctrl := NewController(testSettings(), client, prom, "services", "pedestrian")
	ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)

	ctx := context.Background()
	// scheduler harus tetap pilih node a
	res, err := ctrl.ReconcileScheduler(ctx)
	if err != nil || len(res) != 1 || res[0].Node != "a" {
		t.Fatalf("expected pod bound to a under nodeAffinity, got %+v err=%v", res, err)
	}
	if len(bindings) != 1 || bindings[0].Target.Name != "a" {
		t.Fatalf("unexpected bindings: %+v", bindings)
	}

	// anggap pod nya udah jalan dan ready di node a
	pending.Spec.NodeName = "a"
	pending.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
	if _, err := client.CoreV1().Pods("services").Update(ctx, pending, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	// descheduler juga ga boleh mindahin ke node b
	cand, err := ctrl.ReconcileDescheduler(ctx)
	if err != nil || cand != nil {
		t.Fatalf("expected descheduler not to evict toward disallowed node b, cand=%+v err=%v", cand, err)
	}
}

// cek dua kondisi yg harus diabaikan
func TestSchedulerAndDeschedulerIgnoreMissingAndOtherScheduler(t *testing.T) {
	// kasus 1: deployment nya belum ada, misal lagi reset antar eksperimen
	// scheduler dan descheduler diam aja, ga error
	clientMissing := fake.NewSimpleClientset(makeTestNode("a", "4", "4Gi"))
	prom := &fakeTelemetry{
		cpu:     map[string]float64{"a": 0.2},
		traffic: map[string]float64{"a": 1.0},
	}
	ctrl := NewController(testSettings(), clientMissing, prom, "services", "pedestrian")
	ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)
	ctx := context.Background()
	if bound, err := ctrl.ReconcileScheduler(ctx); err != nil || len(bound) != 0 {
		t.Fatalf("expected nil on missing deployment scheduler, got bound=%+v err=%v", bound, err)
	}
	if cand, err := ctrl.ReconcileDescheduler(ctx); err != nil || cand != nil {
		t.Fatalf("expected nil on missing deployment descheduler, got cand=%+v err=%v", cand, err)
	}

	// kasus 2: deployment nya pakai default scheduler
	dep := makeTestDeployment(1)
	dep.Spec.Template.Spec.SchedulerName = "default-scheduler"
	baselinePod := makeTestPod("base-0", "uid-base", "a", "default-scheduler", true, "1", "1Gi")
	clientBase := fake.NewSimpleClientset(
		makeTestNode("a", "4", "4Gi"),
		makeTestNode("b", "4", "4Gi"),
		dep,
		baselinePod,
	)
	// semua request di node b, jadi kalau ga diabaikan pod nya bakal dipindah
	promBase := &fakeTelemetry{
		cpu:     map[string]float64{"a": 0.2, "b": 0.2},
		traffic: map[string]float64{"a": 0.0, "b": 10.0},
	}
	ctrlBase := NewController(testSettings(), clientBase, promBase, "services", "pedestrian")
	ctrlBase.Logger = log.New(&bytes.Buffer{}, "", 0)
	// pod nya ga boleh dikeluarin
	cand, err := ctrlBase.ReconcileDescheduler(ctx)
	if err != nil || cand != nil {
		t.Fatalf("descheduler must ignore default-scheduler baseline deployment, cand=%+v err=%v", cand, err)
	}
}

// timer 30 detik yg datang sedikit lebih cepat tetap diproses, ga ke-skip
func TestDeschedulerTickerPathDoesNotDoubleGateJitter(t *testing.T) {
	settings := testSettings()
	settings.DescheduleIntervalSeconds = 30

	dep := makeTestDeployment(1)
	// pod nya di node a, semua request di node b, jadi harusnya dipindah
	pod := makeTestPod("app-0", "uid-0", "a", settings.SchedulerName, true, "1", "1Gi")
	client := fake.NewSimpleClientset(
		makeTestNode("a", "4", "4Gi"),
		makeTestNode("b", "4", "4Gi"),
		dep,
		pod,
	)
	prom := &fakeTelemetry{
		cpu:     map[string]float64{"a": 0.2, "b": 0.2},
		traffic: map[string]float64{"a": 0.0, "b": 10.0},
	}

	ctrl := NewController(settings, client, prom, "services", "pedestrian")
	ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)
	now := time.Unix(1000, 0)
	ctrl.Now = func() time.Time { return now }

	ctx := context.Background()
	// putaran pertama: pod dikeluarin
	if cand, err := ctrl.reconcileDescheduler(ctx, false); err != nil || cand == nil {
		t.Fatalf("expected initial eviction, got cand=%+v err=%v", cand, err)
	}

	// putaran berikutnya datang di detik 29.9, kurang dikit dari 30
	now = now.Add(29900 * time.Millisecond)
	// kalau dipanggil langsung, interval dicek, jadi ditolak
	if cand, err := ctrl.ReconcileDescheduler(ctx); err != nil || cand != nil {
		t.Fatalf("direct ReconcileDescheduler should still enforce interval, got cand=%+v err=%v", cand, err)
	}
	// kalau dari timer, interval ga dicek lagi, jadi tetap diproses
	if cand, err := ctrl.reconcileDescheduler(ctx, false); err != nil || cand == nil {
		t.Fatalf("ticker path reconcileDescheduler(false) must not skip jittered 30s tick, got cand=%+v err=%v", cand, err)
	}
}

// helper, bikin pod yg lagi terminating (DeletionTimestamp nya keisi)
func makeTerminatingPod(name, uid, node, scheduler, cpuReq, memReq string, deletedAt time.Time) *corev1.Pod {
	pod := makeTestPod(name, uid, node, scheduler, true, cpuReq, memReq)
	ts := metav1.NewTime(deletedAt)
	pod.DeletionTimestamp = &ts
	return pod
}

// pod lama yg masih terminating ga menunda descheduler
// tapi resource nya tetap dihitung kepakai sampai pod nya hilang
func TestDeschedulerEvictsWhileOldPodIsTerminating(t *testing.T) {
	now := time.Unix(1000, 0)
	settings := testSettings()
	settings.DescheduleIntervalSeconds = 30

	// kasus 1: 5 pod ready (4 di a, 1 di b) dan 1 pod lama masih terminating
	// semua request ada di node b
	t.Run("five-ready-plus-one-terminating-can-evict", func(t *testing.T) {
		terminatingOld := makeTerminatingPod("app-0", "uid-0", "a", settings.SchedulerName, "1", "1Gi", now)
		client := fake.NewSimpleClientset(
			makeTestNode("a", "10", "10Gi"),
			makeTestNode("b", "10", "10Gi"),
			makeTestDeployment(5),
			terminatingOld,
			makeTestPod("app-1", "uid-1", "a", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-2", "uid-2", "a", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-3", "uid-3", "a", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-4", "uid-4", "a", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-5", "uid-5", "b", settings.SchedulerName, true, "1", "1Gi"),
		)
		var evicted []string
		// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
		client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
			if action.GetSubresource() == "eviction" {
				ca := action.(k8stesting.CreateAction)
				evicted = append(evicted, ca.GetObject().(metav1.Object).GetName())
				return true, ca.GetObject(), nil
			}
			return false, nil, nil
		})

		prom := &fakeTelemetry{
			cpu:     map[string]float64{"a": 0.2, "b": 0.2},
			traffic: map[string]float64{"a": 0.0, "b": 10.0},
		}
		ctrl := NewController(settings, client, prom, "services", "pedestrian")
		ctrl.Now = func() time.Time { return now }
		ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)

		cand, err := ctrl.ReconcileDescheduler(context.Background())
		// tetap harus ada yg dipindah dari a ke b
		if err != nil || cand == nil {
			t.Fatalf("expected eviction while old pod drains, got cand=%+v err=%v", cand, err)
		}
		if cand.Source != "a" || cand.Destination != "b" {
			t.Fatalf("expected source=a dest=b, got %+v", cand)
		}
		// yg dikeluarin app-1, bukan app-0 yg udah terminating
		if len(evicted) != 1 || evicted[0] != "app-1" {
			t.Fatalf("expected single eviction of non-terminating app-1, got %v", evicted)
		}
	})

	// kasus 2: node b cuma 2 core
	// 1 core dipakai app-5, 1 core lagi masih dipegang pod yg terminating
	t.Run("terminating-pod-resources-still-accounted-for", func(t *testing.T) {
		terminatingOnB := makeTerminatingPod("app-0", "uid-0", "b", settings.SchedulerName, "1", "1Gi", now)
		client := fake.NewSimpleClientset(
			makeTestNode("a", "10", "10Gi"),
			makeTestNode("b", "2", "2Gi"),
			makeTestDeployment(5),
			terminatingOnB,
			makeTestPod("app-1", "uid-1", "a", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-2", "uid-2", "a", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-3", "uid-3", "a", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-4", "uid-4", "a", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-5", "uid-5", "b", settings.SchedulerName, true, "1", "1Gi"),
		)
		var evicted []string
		// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
		client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
			if action.GetSubresource() == "eviction" {
				ca := action.(k8stesting.CreateAction)
				evicted = append(evicted, ca.GetObject().(metav1.Object).GetName())
				return true, ca.GetObject(), nil
			}
			return false, nil, nil
		})

		prom := &fakeTelemetry{
			cpu:     map[string]float64{"a": 0.2, "b": 0.2},
			traffic: map[string]float64{"a": 0.0, "b": 10.0},
		}
		ctrl := NewController(settings, client, prom, "services", "pedestrian")
		ctrl.Now = func() time.Time { return now }
		ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)

		cand, err := ctrl.ReconcileDescheduler(context.Background())
		// node b belum punya ruang, jadi ga ada yg dipindah
		if err != nil || cand != nil {
			t.Fatalf("expected no eviction when terminating pod exhausts destination capacity, got cand=%+v err=%v", cand, err)
		}
		if len(evicted) != 0 {
			t.Fatalf("expected no eviction, got %v", evicted)
		}
	})
}

// descheduler nunda kalau pod pengganti belum beres
func TestDeschedulerDefersWhenReplacementNotSettled(t *testing.T) {
	now := time.Unix(1000, 0)
	settings := testSettings()
	settings.DescheduleIntervalSeconds = 30

	// 4 kondisi pod pengganti yg belum beres
	tests := []struct {
		name           string
		replacementPod *corev1.Pod
		bindFirst      bool
	}{
		{
			// belum dibuat
			name:           "missing",
			replacementPod: nil,
		},
		{
			// udah dibuat, belum punya node
			name:           "unbound",
			replacementPod: makeTestPod("app-5", "uid-5", "", settings.SchedulerName, false, "1", "1Gi"),
		},
		{
			// udah punya node, belum ready
			name:           "unready",
			replacementPod: makeTestPod("app-5", "uid-5", "b", settings.SchedulerName, false, "1", "1Gi"),
		},
		{
			// udah di-bind, tapi node name nya belum kelihatan
			name:           "still-binding",
			replacementPod: makeTestPod("app-5", "uid-5", "", settings.SchedulerName, false, "1", "1Gi"),
			bindFirst:      true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// target 5 pod, tapi baru 4 yg ready. pod lama app-0 masih terminating
			objects := []runtime.Object{
				makeTestNode("a", "10", "10Gi"),
				makeTestNode("b", "10", "10Gi"),
				makeTestDeployment(5),
				makeTerminatingPod("app-0", "uid-0", "a", settings.SchedulerName, "1", "1Gi", now),
				makeTestPod("app-1", "uid-1", "a", settings.SchedulerName, true, "1", "1Gi"),
				makeTestPod("app-2", "uid-2", "a", settings.SchedulerName, true, "1", "1Gi"),
				makeTestPod("app-3", "uid-3", "a", settings.SchedulerName, true, "1", "1Gi"),
				makeTestPod("app-4", "uid-4", "a", settings.SchedulerName, true, "1", "1Gi"),
			}
			// tambahin pod pengganti sesuai kondisi yg dites
			if tc.replacementPod != nil {
				objects = append(objects, tc.replacementPod)
			}
			client := fake.NewSimpleClientset(objects...)
			var evicted []string
			// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
			client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
				ca := action.(k8stesting.CreateAction)
				if action.GetSubresource() == "eviction" {
					evicted = append(evicted, ca.GetObject().(metav1.Object).GetName())
					return true, ca.GetObject(), nil
				}
				if action.GetSubresource() == "binding" {
					return true, ca.GetObject(), nil
				}
				return false, nil, nil
			})

			prom := &fakeTelemetry{
				cpu:     map[string]float64{"a": 0.2, "b": 0.2},
				traffic: map[string]float64{"a": 0.0, "b": 10.0},
			}
			ctrl := NewController(settings, client, prom, "services", "pedestrian")
			ctrl.Now = func() time.Time { return now }
			var logs bytes.Buffer
			ctrl.Logger = log.New(&logs, "", 0)

			ctx := context.Background()
			// khusus still-binding: jalanin scheduler dulu biar ada temporary record
			if tc.bindFirst {
				bound, err := ctrl.ReconcileScheduler(ctx)
				if err != nil || len(bound) != 1 || bound[0].Pod != "app-5" {
					t.Fatalf("expected app-5 bound in-flight, got bound=%+v err=%v", bound, err)
				}
				if len(ctrl.inFlightBindings) != 1 {
					t.Fatalf("expected 1 in-flight binding, got %d", len(ctrl.inFlightBindings))
				}
			}

			// di semua kondisi, descheduler harus nunda dan nulis alasannya di log
			cand, err := ctrl.ReconcileDescheduler(ctx)
			if err != nil || cand != nil {
				t.Fatalf("expected descheduler to defer (%s), got cand=%+v err=%v", tc.name, cand, err)
			}
			if len(evicted) != 0 {
				t.Fatalf("expected no eviction (%s), got %v", tc.name, evicted)
			}
			if !strings.Contains(logs.String(), "pods-not-settled") {
				t.Fatalf("expected pods-not-settled log (%s), got:\n%s", tc.name, logs.String())
			}
		})
	}
}

// pod yg udah terminating ga boleh di-evict lagi
func TestDeschedulerNeverEvictsTerminatingPod(t *testing.T) {
	now := time.Unix(1000, 0)

	// kasus 1: di node a ada app-0 (terminating) dan app-1 (aktif)
	// semua request ada di node b
	t.Run("skips-terminating-pod-with-earlier-name-on-source", func(t *testing.T) {
		settings := testSettings()
		client := fake.NewSimpleClientset(
			makeTestNode("a", "10", "10Gi"),
			makeTestNode("b", "10", "10Gi"),
			makeTestDeployment(5),
			makeTerminatingPod("app-0", "uid-0", "a", settings.SchedulerName, "1", "1Gi", now),
			makeTestPod("app-1", "uid-1", "a", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-2", "uid-2", "b", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-3", "uid-3", "b", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-4", "uid-4", "b", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-5", "uid-5", "b", settings.SchedulerName, true, "1", "1Gi"),
		)
		var evicted []string
		// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
		client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
			if action.GetSubresource() == "eviction" {
				ca := action.(k8stesting.CreateAction)
				evicted = append(evicted, ca.GetObject().(metav1.Object).GetName())
				return true, ca.GetObject(), nil
			}
			return false, nil, nil
		})

		prom := &fakeTelemetry{
			cpu:     map[string]float64{"a": 0.2, "b": 0.2},
			traffic: map[string]float64{"a": 0.0, "b": 10.0},
		}
		ctrl := NewController(settings, client, prom, "services", "pedestrian")
		ctrl.Now = func() time.Time { return now }
		ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)

		cand, err := ctrl.ReconcileDescheduler(context.Background())
		if err != nil || cand == nil {
			t.Fatalf("expected eviction of non-terminating pod, got cand=%+v err=%v", cand, err)
		}
		// harus app-1 yg kepilih, walaupun app-0 urutan namanya duluan
		if len(evicted) != 1 || evicted[0] != "app-1" {
			t.Fatalf("expected app-1 evicted (never terminating app-0), got %v", evicted)
		}
	})

	// kasus 2: node a isinya cuma pod terminating
	// 5 pod aktif semuanya di node b, request paling banyak di node c
	t.Run("ignores-node-hosting-only-terminating-pod-as-source", func(t *testing.T) {
		settings := testSettings()
		settings.EligibleNodes = []string{"a", "b", "c"}
		client := fake.NewSimpleClientset(
			makeTestNode("a", "10", "10Gi"),
			makeTestNode("b", "10", "10Gi"),
			makeTestNode("c", "10", "10Gi"),
			makeTestDeployment(5),
			makeTerminatingPod("app-0", "uid-0", "a", settings.SchedulerName, "1", "1Gi", now),
			makeTestPod("app-1", "uid-1", "b", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-2", "uid-2", "b", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-3", "uid-3", "b", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-4", "uid-4", "b", settings.SchedulerName, true, "1", "1Gi"),
			makeTestPod("app-5", "uid-5", "b", settings.SchedulerName, true, "1", "1Gi"),
		)
		var evicted []string
		// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
		client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
			if action.GetSubresource() == "eviction" {
				ca := action.(k8stesting.CreateAction)
				evicted = append(evicted, ca.GetObject().(metav1.Object).GetName())
				return true, ca.GetObject(), nil
			}
			return false, nil, nil
		})

		prom := &fakeTelemetry{
			cpu:     map[string]float64{"a": 0.2, "b": 0.2, "c": 0.2},
			traffic: map[string]float64{"a": 0.0, "b": 1.0, "c": 10.0},
		}
		ctrl := NewController(settings, client, prom, "services", "pedestrian")
		ctrl.Now = func() time.Time { return now }
		ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)

		cand, err := ctrl.ReconcileDescheduler(context.Background())
		if err != nil || cand == nil {
			t.Fatalf("expected eviction from node b toward c, got cand=%+v err=%v", cand, err)
		}
		// node a ga dianggap node asal, yg pindah pod dari b ke c
		if cand.Source != "b" || cand.Destination != "c" {
			t.Fatalf("expected source=b dest=c (not terminating-only node a), got %+v", cand)
		}
		if len(evicted) != 1 || evicted[0] != "app-1" {
			t.Fatalf("expected app-1 evicted (never terminating app-0), got %v", evicted)
		}
	})
}

// replay data dari uji coba di testbed, request pindah dari gnb-2 ke gnb-3
func TestDeschedulerSmokeRunOfflineReplay(t *testing.T) {
	// jam kejadian aslinya
	now := time.Date(2026, 11, 19, 10, 21, 17, 0, time.UTC)
	settings := testSettings()
	settings.EligibleNodes = []string{"gnb1", "gnb-2", "gnb-3"}
	settings.DescheduleIntervalSeconds = 30

	// target 5 replika, kebutuhan pod 500m cpu dan 256Mi ram
	dep := makeTestDeployment(5)
	dep.Spec.Template.Spec.Containers[0].Resources.Requests = corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse("500m"),
		corev1.ResourceMemory: resource.MustParse("256Mi"),
	}

	// beban lain di tiap node, sisa cpu gnb-1 paling kecil
	sysGnb1 := makeTestPod("sys-gnb1", "uid-sys-1", "gnb1", "default-scheduler", true, "4500m", "9Gi")
	sysGnb1.Namespace = "kube-system"
	sysGnb1.Labels = map[string]string{"app": "system"}
	sysGnb2 := makeTestPod("sys-gnb2", "uid-sys-2", "gnb-2", "default-scheduler", true, "1", "8Gi")
	sysGnb2.Namespace = "kube-system"
	sysGnb2.Labels = map[string]string{"app": "system"}
	sysGnb3 := makeTestPod("sys-gnb3", "uid-sys-3", "gnb-3", "default-scheduler", true, "1", "8Gi")
	sysGnb3.Namespace = "kube-system"
	sysGnb3.Labels = map[string]string{"app": "system"}

	client := fake.NewSimpleClientset(
		makeTestNode("gnb1", "8", "16Gi"),
		makeTestNode("gnb-2", "20", "64Gi"),
		makeTestNode("gnb-3", "20", "64Gi"),
		dep,
		sysGnb1, sysGnb2, sysGnb3,
		// pod lama di gnb-3 yg masih terminating (preStop 35 detik)
		makeTerminatingPod("app-nqqsq", "uid-nqqsq", "gnb-3", settings.SchedulerName, "500m", "256Mi", now.Add(-29*time.Second)),
		// 5 pod aktif: 4 di gnb-2, 1 di gnb-3
		makeTestPod("app-22jnb", "uid-22jnb", "gnb-2", settings.SchedulerName, true, "500m", "256Mi"),
		makeTestPod("app-p5whl", "uid-p5whl", "gnb-2", settings.SchedulerName, true, "500m", "256Mi"),
		makeTestPod("app-p8954", "uid-p8954", "gnb-2", settings.SchedulerName, true, "500m", "256Mi"),
		makeTestPod("app-p8frr", "uid-p8frr", "gnb-2", settings.SchedulerName, true, "500m", "256Mi"),
		makeTestPod("app-tzljf", "uid-tzljf", "gnb-3", settings.SchedulerName, true, "500m", "256Mi"),
	)

	var evicted []string
	// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
	client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		ca := action.(k8stesting.CreateAction)
		if action.GetSubresource() == "eviction" {
			evicted = append(evicted, ca.GetObject().(metav1.Object).GetName())
			return true, ca.GetObject(), nil
		}
		if action.GetSubresource() == "binding" {
			return true, ca.GetObject(), nil
		}
		return false, nil, nil
	})

	// request masih numpuk di gnb-2
	prom := &fakeTelemetry{
		cpu:     map[string]float64{"gnb1": 0.2, "gnb-2": 0.2, "gnb-3": 0.2},
		traffic: map[string]float64{"gnb1": 150, "gnb-2": 1496, "gnb-3": 150},
	}

	ctrl := NewController(settings, client, prom, "services", "pedestrian")
	ctrl.Now = func() time.Time { return now }
	var logs bytes.Buffer
	ctrl.Logger = log.New(&logs, "", 0)

	ctx := context.Background()

	// tahap 1: ga boleh ada yg dipindah
	// gnb-2 emang paling rame (83% request), tapi udah punya 4 dari 5 pod (80%), jadi udah cukup
	// kalau pod gnb-3 dikeluarin, node terbaik buat penggantinya tetap gnb-3, jadi percuma
	cand, err := ctrl.ReconcileDescheduler(ctx)
	if err != nil {
		t.Fatalf("ReconcileDescheduler at 10:21:17 failed: %v", err)
	}
	if cand != nil {
		t.Fatalf("expected bad gnb-3 eviction skipped at 10:21:17, got cand=%+v", cand)
	}
	if len(evicted) != 0 {
		t.Fatalf("expected zero evictions at 10:21:17, got %v", evicted)
	}
	if !strings.Contains(logs.String(), "below-min-score-improvement") {
		t.Fatalf("expected below-min-score-improvement log at 10:21:17, got:\n%s", logs.String())
	}

	// tahap 2: 30 detik kemudian, pod lama udah hilang dan request pindah ke gnb-3
	if err := client.CoreV1().Pods("services").Delete(ctx, "app-nqqsq", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(30 * time.Second)
	prom.traffic = map[string]float64{"gnb1": 150, "gnb-2": 150, "gnb-3": 503}

	// 1 pod gnb-2 harus dipindah ke gnb-3
	cand, err = ctrl.ReconcileDescheduler(ctx)
	if err != nil || cand == nil {
		t.Fatalf("expected eviction from gnb-2 to gnb-3 at 10:21:47, got cand=%+v err=%v", cand, err)
	}
	if cand.Source != "gnb-2" || cand.Destination != "gnb-3" {
		t.Fatalf("expected source=gnb-2 dest=gnb-3 at 10:21:47, got %+v", cand)
	}
	if len(evicted) != 1 || evicted[0] != "app-22jnb" {
		t.Fatalf("expected app-22jnb evicted from gnb-2, got %v", evicted)
	}

	// tahap 3: tiruin kerjaan kubernetes, pod yg di-evict jadi terminating
	evictedPod, err := client.CoreV1().Pods("services").Get(ctx, "app-22jnb", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ts := metav1.NewTime(now)
	evictedPod.DeletionTimestamp = &ts
	if _, err := client.CoreV1().Pods("services").Update(ctx, evictedPod, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	// penggantinya dibuat, belum punya node
	replacement := makeTestPod("app-chckk", "uid-chckk", "", settings.SchedulerName, false, "500m", "256Mi")
	if _, err := client.CoreV1().Pods("services").Create(ctx, replacement, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	// scheduler harus naruh penggantinya di gnb-3
	bound, err := ctrl.ReconcileScheduler(ctx)
	if err != nil || len(bound) != 1 || bound[0] != (BoundPodResult{Pod: "app-chckk", Node: "gnb-3"}) {
		t.Fatalf("expected replacement bound to gnb-3, got bound=%+v err=%v", bound, err)
	}
}

// replay uji coba lain, pakai jumlah request di window 5 detik
func TestDeschedulerSteepScoreSmoke5sPlacementWindowReplay(t *testing.T) {
	// jam kejadian aslinya
	now := time.Date(2026, 11, 19, 10, 56, 37, 850000000, time.UTC)
	settings := testSettings()
	settings.EligibleNodes = []string{"gnb1", "gnb-2", "gnb-3"}
	settings.DescheduleIntervalSeconds = 30

	// target 5 replika, kebutuhan pod 500m cpu dan 256Mi ram
	dep := makeTestDeployment(5)
	dep.Spec.Template.Spec.Containers[0].Resources.Requests = corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse("500m"),
		corev1.ResourceMemory: resource.MustParse("256Mi"),
	}

	// beban lain di tiap node, sisa cpu gnb-1 paling kecil
	sysGnb1 := makeTestPod("sys-gnb1", "uid-sys-1", "gnb1", "default-scheduler", true, "4500m", "9Gi")
	sysGnb1.Namespace = "kube-system"
	sysGnb1.Labels = map[string]string{"app": "system"}
	sysGnb2 := makeTestPod("sys-gnb2", "uid-sys-2", "gnb-2", "default-scheduler", true, "1", "8Gi")
	sysGnb2.Namespace = "kube-system"
	sysGnb2.Labels = map[string]string{"app": "system"}
	sysGnb3 := makeTestPod("sys-gnb3", "uid-sys-3", "gnb-3", "default-scheduler", true, "1", "8Gi")
	sysGnb3.Namespace = "kube-system"
	sysGnb3.Labels = map[string]string{"app": "system"}

	client := fake.NewSimpleClientset(
		makeTestNode("gnb1", "8", "16Gi"),
		makeTestNode("gnb-2", "20", "64Gi"),
		makeTestNode("gnb-3", "20", "64Gi"),
		dep,
		sysGnb1, sysGnb2, sysGnb3,
		// pod lama di gnb-3 yg masih terminating
		makeTerminatingPod("app-dx2cz", "uid-dx2cz", "gnb-3", settings.SchedulerName, "500m", "256Mi", now.Add(-30*time.Second)),
		// 5 pod aktif: gnb-1 1, gnb-2 2, gnb-3 2
		makeTestPod("app-2d45k", "uid-2d45k", "gnb1", settings.SchedulerName, true, "500m", "256Mi"),
		makeTestPod("app-g5llp", "uid-g5llp", "gnb-2", settings.SchedulerName, true, "500m", "256Mi"),
		makeTestPod("app-l99gg", "uid-l99gg", "gnb-2", settings.SchedulerName, true, "500m", "256Mi"),
		makeTestPod("app-qwd5d", "uid-qwd5d", "gnb-3", settings.SchedulerName, true, "500m", "256Mi"),
		makeTestPod("app-z4pw9", "uid-z4pw9", "gnb-3", settings.SchedulerName, true, "500m", "256Mi"),
	)

	var evicted []string
	// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
	client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetSubresource() == "eviction" {
			ca := action.(k8stesting.CreateAction)
			evicted = append(evicted, ca.GetObject().(metav1.Object).GetName())
			return true, ca.GetObject(), nil
		}
		return false, nil, nil
	})

	// jumlah request 5 detik terakhir: 50, 121, 86. dibagi 5 biar jadi rps
	prom := &fakeTelemetry{
		cpu:     map[string]float64{"gnb1": 0.2, "gnb-2": 0.2, "gnb-3": 0.2},
		traffic: map[string]float64{"gnb1": 50.0 / 5.0, "gnb-2": 121.0 / 5.0, "gnb-3": 86.0 / 5.0},
	}
	ctrl := NewController(settings, client, prom, "services", "pedestrian")
	ctrl.Now = func() time.Time { return now }
	ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)

	ctx := context.Background()
	// tahap 1: porsi pod masih mendekati porsi request, jadi ga ada yg dipindah
	cand, err := ctrl.ReconcileDescheduler(ctx)
	if err != nil {
		t.Fatalf("ReconcileDescheduler at +4.726s failed: %v", err)
	}
	if cand != nil || len(evicted) != 0 {
		t.Fatalf("expected no eviction at +4.726s under 5s/1s metric, got cand=%+v evicted=%v", cand, evicted)
	}

	// tahap 2: 30 detik kemudian gnb-3 jadi yg paling rame (50, 50, 112)
	now = now.Add(30 * time.Second)
	prom.traffic = map[string]float64{"gnb1": 50.0 / 5.0, "gnb-2": 50.0 / 5.0, "gnb-3": 112.0 / 5.0}
	cand, err = ctrl.ReconcileDescheduler(ctx)
	if err != nil || cand == nil {
		t.Fatalf("expected eviction toward gnb-3 once 5s metric sees gnb-3 ahead, got cand=%+v err=%v", cand, err)
	}
	// 1 pod harus dipindah dari gnb-2 ke gnb-3
	if cand.Source != "gnb-2" || cand.Destination != "gnb-3" {
		t.Fatalf("expected source=gnb-2 dest=gnb-3, got %+v", cand)
	}
}

// helper, bikin cluster tiruan isi 3 node an-mec: gnb-1 4 core, gnb-2 dan gnb-3 24 core
func makeS0ClusterObjects(replicas int32) []runtime.Object {
	dep := makeTestDeployment(replicas)
	dep.Spec.Template.Spec.Containers[0].Resources.Requests = corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse("500m"),
		corev1.ResourceMemory: resource.MustParse("256Mi"),
	}
	// beban lain di tiap node, dari namespace lain tapi tetap makan kapasitas
	bg := func(name, node, cpu, mem string) *corev1.Pod {
		p := makeTestPod(name, "uid-"+name, node, "default-scheduler", true, cpu, mem)
		p.Namespace = "kube-system"
		p.Labels = map[string]string{"app": "system"}
		return p
	}
	return []runtime.Object{
		makeTestNode("gnb1", "4", "7940Mi"),
		makeTestNode("gnb-2", "24", "31260Mi"),
		makeTestNode("gnb-3", "24", "31260Mi"),
		dep,
		bg("bg-gnb1", "gnb1", "1510m", "992Mi"),
		bg("bg-gnb2", "gnb-2", "4070m", "3104Mi"),
		bg("bg-gnb3", "gnb-3", "2770m", "1376Mi"),
	}
}

// helper, config dengan 3 node an-mec
func s0Settings() *config.Settings {
	s := testSettings()
	s.EligibleNodes = []string{"gnb1", "gnb-2", "gnb-3"}
	return s
}

// pod terminating ga dihitung di jumlah pod, tapi resource nya masih kepakai
func TestItem9TerminatingPodsAndSinglePodList(t *testing.T) {
	now := time.Unix(2000, 0)

	// kasus 1: target 9 pod. yg aktif 4:2:2, 1 pending, 1 terminating di gnb-3
	t.Run("terminating_pod_on_an_does_not_inflate_R_or_count", func(t *testing.T) {
		objs := makeS0ClusterObjects(9)
		objs = append(objs,
			makeTerminatingPod("term-g3", "uid-term-g3", "gnb-3", "mec-placement-scheduler", "500m", "256Mi", now),
			makeTestPod("g1-0", "uid-g1-0", "gnb1", "mec-placement-scheduler", true, "500m", "256Mi"),
			makeTestPod("g1-1", "uid-g1-1", "gnb1", "mec-placement-scheduler", true, "500m", "256Mi"),
			makeTestPod("g1-2", "uid-g1-2", "gnb1", "mec-placement-scheduler", true, "500m", "256Mi"),
			makeTestPod("g1-3", "uid-g1-3", "gnb1", "mec-placement-scheduler", true, "500m", "256Mi"),
			makeTestPod("g2-0", "uid-g2-0", "gnb-2", "mec-placement-scheduler", true, "500m", "256Mi"),
			makeTestPod("g2-1", "uid-g2-1", "gnb-2", "mec-placement-scheduler", true, "500m", "256Mi"),
			makeTestPod("g3-0", "uid-g3-0", "gnb-3", "mec-placement-scheduler", true, "500m", "256Mi"),
			makeTestPod("g3-1", "uid-g3-1", "gnb-3", "mec-placement-scheduler", true, "500m", "256Mi"),
			makeTestPod("pending-9", "uid-p9", "", "mec-placement-scheduler", false, "500m", "256Mi"),
		)
		client := fake.NewSimpleClientset(objs...)
		// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
		client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
			if action.GetSubresource() == "binding" {
				return true, action.(k8stesting.CreateAction).GetObject(), nil
			}
			return false, nil, nil
		})
		prom := &fakeTelemetry{
			cpu:     map[string]float64{"gnb1": 0.2, "gnb-2": 0.2, "gnb-3": 0.2},
			traffic: map[string]float64{"gnb1": 50, "gnb-2": 25, "gnb-3": 25},
		}
		ctrl := NewController(s0Settings(), client, prom, "services", "pedestrian")
		ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)

		// cek langsung hasil hitungannya
		// total replika harus 9, pod di gnb-3 harus 2 (yg terminating ga ikut)
		dep, _ := client.AppsV1().Deployments("services").Get(context.Background(), "pedestrian", metav1.GetOptions{})
		allPods, _ := client.CoreV1().Pods(corev1.NamespaceAll).List(context.Background(), metav1.ListOptions{})
		wPods, err := ctrl.filterWorkloadPods(dep, allPods.Items)
		if err != nil {
			t.Fatal(err)
		}
		counts, totalR := ctrl.computePodCounts(dep, wPods, nil)
		if totalR != 9 {
			t.Fatalf("R = %d, want 9 (Spec.Replicas)", totalR)
		}
		if counts["gnb-3"] != 2 {
			t.Fatalf("gnb-3 count = %d, want 2 (terminating pod excluded)", counts["gnb-3"])
		}

		// gnb-1 udah penuh, gnb-2 dan gnb-3 skornya seri
		// jadi pod nya ke gnb-3 yg sisa cpu nya lebih besar
		bound, err := ctrl.ReconcileScheduler(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(bound) != 1 || bound[0] != (BoundPodResult{Pod: "pending-9", Node: "gnb-3"}) {
			t.Fatalf("expected pending-9 bound to gnb-3, got %+v", bound)
		}
	})

	// kasus 2: di gnb-1 ada 3 pod aktif dan 1 terminating
	// sisa cpu nya 490m, kurang dari kebutuhan pod 500m
	t.Run("gnb1_full_with_terminating_pod_still_blocked_by_allocated", func(t *testing.T) {
		objs := makeS0ClusterObjects(9)
		objs = append(objs,
			makeTerminatingPod("term-g1", "uid-term-g1", "gnb1", "mec-placement-scheduler", "500m", "256Mi", now),
			makeTestPod("g1-0", "uid-g1-0", "gnb1", "mec-placement-scheduler", true, "500m", "256Mi"),
			makeTestPod("g1-1", "uid-g1-1", "gnb1", "mec-placement-scheduler", true, "500m", "256Mi"),
			makeTestPod("g1-2", "uid-g1-2", "gnb1", "mec-placement-scheduler", true, "500m", "256Mi"),
			makeTestPod("pending-new", "uid-pnew", "", "mec-placement-scheduler", false, "500m", "256Mi"),
		)
		client := fake.NewSimpleClientset(objs...)
		// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
		client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
			if action.GetSubresource() == "binding" {
				return true, action.(k8stesting.CreateAction).GetObject(), nil
			}
			return false, nil, nil
		})
		prom := &fakeTelemetry{
			cpu:     map[string]float64{"gnb1": 0.2, "gnb-2": 0.2, "gnb-3": 0.2},
			traffic: map[string]float64{"gnb1": 80, "gnb-2": 10, "gnb-3": 10},
		}
		ctrl := NewController(s0Settings(), client, prom, "services", "pedestrian")
		ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)

		bound, err := ctrl.ReconcileScheduler(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		// walaupun 80% request di gnb-1, pod baru ga boleh masuk ke sana
		if len(bound) != 1 || bound[0].Node == "gnb1" {
			t.Fatalf("gnb1 full with terminating pod must not accept new pod, got %+v", bound)
		}
		// jadinya ke gnb-3
		if bound[0].Node != "gnb-3" {
			t.Fatalf("expected overflow to gnb-3, got %+v", bound)
		}
	})
}

// 6 pod dibuat beruntun, tapi node name nya ga pernah ke-update di kubernetes
func TestItem9BurstSixPodsFrozenPodListOverlayOnly(t *testing.T) {
	// awalnya udah ada 1 pod di tiap node, target 9 replika
	objs := makeS0ClusterObjects(9)
	objs = append(objs,
		makeTestPod("init-g1", "uid-init-g1", "gnb1", "mec-placement-scheduler", true, "500m", "256Mi"),
		makeTestPod("init-g2", "uid-init-g2", "gnb-2", "mec-placement-scheduler", true, "500m", "256Mi"),
		makeTestPod("init-g3", "uid-init-g3", "gnb-3", "mec-placement-scheduler", true, "500m", "256Mi"),
	)
	client := fake.NewSimpleClientset(objs...)
	// node name sengaja ga di-update, jadi scheduler cuma bisa ngandelin temporary record
	client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetSubresource() == "binding" {
			return true, action.(k8stesting.CreateAction).GetObject(), nil
		}
		return false, nil, nil
	})
	// 80% request di gnb-1, padahal gnb-1 cuma muat 4 pod
	prom := &fakeTelemetry{
		cpu:     map[string]float64{"gnb1": 0.2, "gnb-2": 0.2, "gnb-3": 0.2},
		traffic: map[string]float64{"gnb1": 80, "gnb-2": 10, "gnb-3": 10},
	}
	ctrl := NewController(s0Settings(), client, prom, "services", "pedestrian")
	ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)

	ctx := context.Background()
	counts := map[string]int{"gnb1": 1, "gnb-2": 1, "gnb-3": 1}
	// bikin 1 pod, langsung jalanin scheduler, ulangi 6 kali
	for i := range 6 {
		name := fmt.Sprintf("burst-%d", i)
		pod := makeTestPod(name, "uid-"+name, "", "mec-placement-scheduler", false, "500m", "256Mi")
		if _, err := client.CoreV1().Pods("services").Create(ctx, pod, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		bound, err := ctrl.ReconcileScheduler(ctx)
		if err != nil {
			t.Fatalf("burst call %d failed: %v", i, err)
		}
		if len(bound) != 1 {
			t.Fatalf("burst call %d bound %d pods, want 1", i, len(bound))
		}
		counts[bound[0].Node]++
	}
	got := [3]int{counts["gnb1"], counts["gnb-2"], counts["gnb-3"]}
	// gnb-1 mentok di 4, sisanya kesebar ke gnb-2 dan gnb-3
	want := [3]int{4, 2, 3}
	if got != want {
		t.Fatalf("burst 6-pod placement = %v, want %v", got, want)
	}
}

// kondisi awal eksperimen, belum ada request sama sekali
func TestItem6InitialReplicasWithoutTelemetrySpreadEvenly(t *testing.T) {
	// 3 pod masih pending semua
	objs := makeS0ClusterObjects(3)
	objs = append(objs,
		makeTestPod("init-0", "uid-init-0", "", "mec-placement-scheduler", false, "500m", "256Mi"),
		makeTestPod("init-1", "uid-init-1", "", "mec-placement-scheduler", false, "500m", "256Mi"),
		makeTestPod("init-2", "uid-init-2", "", "mec-placement-scheduler", false, "500m", "256Mi"),
	)
	client := fake.NewSimpleClientset(objs...)
	// cegat permintaan ke kubernetes tiruan, langsung dianggap berhasil
	client.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetSubresource() == "binding" {
			return true, action.(k8stesting.CreateAction).GetObject(), nil
		}
		return false, nil, nil
	})
	// data cpu ada, data request masih kosong
	prom := &fakeTelemetry{
		cpu:     map[string]float64{"gnb1": 0.2, "gnb-2": 0.2, "gnb-3": 0.2},
		traffic: map[string]float64{},
	}
	ctrl := NewController(s0Settings(), client, prom, "services", "pedestrian")
	ctrl.Logger = log.New(&bytes.Buffer{}, "", 0)

	ctx := context.Background()
	// ketiganya tetap harus dapat node
	bound, err := ctrl.ReconcileScheduler(ctx)
	if err != nil {
		t.Fatalf("ReconcileScheduler failed without telemetry: %v", err)
	}
	if len(bound) != 3 {
		t.Fatalf("expected 3 initial replicas bound, got %+v", bound)
	}
	counts := make(map[string]int)
	for _, b := range bound {
		counts[b.Node]++
	}
	// kesebar rata 1:1:1
	if counts["gnb1"] != 1 || counts["gnb-2"] != 1 || counts["gnb-3"] != 1 {
		t.Fatalf("expected 1:1:1 AN spread without telemetry, got %v", counts)
	}

	// tandain semua pod udah punya node dan ready, biar descheduler ga nunda
	for _, b := range bound {
		p, err := client.CoreV1().Pods("services").Get(ctx, b.Pod, metav1.GetOptions{})
		if err != nil {
			t.Fatal(err)
		}
		p.Spec.NodeName = b.Node
		p.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
		if _, err := client.CoreV1().Pods("services").Update(ctx, p, metav1.UpdateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	// descheduler tetap ga mindahin apa-apa, karena data request nya belum ada
	cand, err := ctrl.ReconcileDescheduler(ctx)
	if err != nil || cand != nil {
		t.Fatalf("expected descheduler noop without telemetry, got cand=%+v err=%v", cand, err)
	}
}
