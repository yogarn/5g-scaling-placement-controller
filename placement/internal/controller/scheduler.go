package controller

import (
	"context"
	"sort"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/yogarn/5g-kubernetes-mec-controller/placement/internal/policy"
)

func (c *Controller) pendingPods(pods []*corev1.Pod) ([]*corev1.Pod, map[string]inFlightBinding) {
	// lock supaya ga race condition; informer bisa update juga
	c.mu.Lock()
	defer c.mu.Unlock()
	var unscheduled []*corev1.Pod
	for _, pod := range pods {
		// skip pod yg sudah punya node, bukan untuk scheduler ini, atau sedang dihapus
		if pod.Spec.NodeName != "" || pod.Spec.SchedulerName != c.Settings.SchedulerName || pod.DeletionTimestamp != nil {
			continue
		}
		// skip pod yg udah di-bind tapi blm keliatan data node nya (in progress)
		if uid := string(pod.UID); uid != "" {
			if _, inFlight := c.inFlightBindings[uid]; inFlight {
				continue
			}
		}
		// append yg masih unscheduled
		unscheduled = append(unscheduled, pod)
	}
	// copy temporary record, biar aman dibaca tanpa lock
	extra := make(map[string]inFlightBinding, len(c.inFlightBindings))
	for uid, b := range c.inFlightBindings {
		extra[uid] = b
	}
	// urutin dari yg paling lama dulu
	sort.Slice(unscheduled, func(i, j int) bool {
		ti, tj := unscheduled[i].CreationTimestamp.Time, unscheduled[j].CreationTimestamp.Time
		if !ti.Equal(tj) {
			return ti.Before(tj)
		}
		// ties by name
		if unscheduled[i].Name != unscheduled[j].Name {
			return unscheduled[i].Name < unscheduled[j].Name
		}
		// ties by uid
		return unscheduled[i].UID < unscheduled[j].UID
	})
	return unscheduled, extra
}

// podCounts = pod dinamis per node (r_n)
// totalReplicas = total pod dinamis, termasuk yg pending (R)
func (c *Controller) computePodCounts(dep *appsv1.Deployment, pods []*corev1.Pod, extra map[string]inFlightBinding) (map[string]int, int) {
	podCounts := make(map[string]int)
	active := 0
	for _, existing := range pods {
		if existing.DeletionTimestamp != nil {
			continue
		}
		active++
		node := existing.Spec.NodeName
		if node == "" {
			node = extra[string(existing.UID)].node
		}
		if node != "" {
			podCounts[node]++
		}
	}
	totalReplicas := active
	if dep.Spec.Replicas != nil && int(*dep.Spec.Replicas) > totalReplicas {
		totalReplicas = int(*dep.Spec.Replicas)
	}
	return podCounts, totalReplicas
}

func (c *Controller) bindPod(ctx context.Context, pod *corev1.Pod, targetNode string, reqs map[string]float64) error {
	// kirim pesan ke kubernetes
	// pod x untuk node y
	binding := &corev1.Binding{
		ObjectMeta: metav1.ObjectMeta{Name: pod.Name, Namespace: c.Namespace},
		Target:     corev1.ObjectReference{APIVersion: "v1", Kind: "Node", Name: targetNode},
	}
	bindStarted := time.Now()
	// fire the pesan
	err := c.Client.CoreV1().Pods(c.Namespace).Bind(ctx, binding, metav1.CreateOptions{})
	c.logDecisionTiming("scheduler_bind", bindStarted, pod.Name)
	// if bad things happens
	// stays pending, try again later
	if err != nil {
		c.Logger.Printf("scheduler binding failed pod=%s uid=%s node=%s err=%v", pod.Name, pod.UID, targetNode, err)
		return err
	}
	// berhasil
	// catat ke alokasi sementara setelah binding
	// sampai node name udah reflected di kubernetes api
	if pod.UID != "" {
		c.mu.Lock()
		c.inFlightBindings[string(pod.UID)] = inFlightBinding{node: targetNode, requests: reqs}
		c.mu.Unlock()
	}
	return nil
}

// setiap pod pending, lewat sini
func (c *Controller) scheduleOnePod(ctx context.Context, pod *corev1.Pod, nodes []policy.Node, kNodes map[string]*corev1.Node, podCounts map[string]int, totalReplicas int) ([]policy.Node, *BoundPodResult, error) {
	// ini ambil kebutuhan pod nya; 500m cpu dan 256m ram
	reqs, err := policy.PodRequests(pod.Spec)
	if err != nil {
		c.Logger.Printf("scheduler skipped pod=%s uid=%s reason=invalid-requests err=%v", pod.Name, pod.UID, err)
		return nodes, nil, nil
	}
	// cek node mana aja yg boleh dipakai
	// cek nodeSelector, nodeAffinity, etc
	// di sini cuma dipakai untuk lock ke an-mec via nodeAffinity
	allowed, err := allowedNodesForSpec(pod.Spec, kNodes)
	if err != nil {
		c.Logger.Printf("scheduler skipped pod=%s uid=%s reason=unsupported-constraints err=%v", pod.Name, pod.UID, err)
		return nodes, nil, nil
	}
	policyStarted := time.Now()
	// mulai proses pilih node
	targetNode, scores, err := policy.ScoreCandidateNode(
		nodes, reqs, podCounts, totalReplicas, c.Settings.CPUSaturation, c.Settings.QMin, "", allowed,
	)
	c.logDecisionTiming("scheduler_score", policyStarted, pod.Name)
	if err != nil {
		return nodes, nil, err
	}
	// kalau somehow gaada node yg layak, skip dulu
	// coba lagi next interval
	if targetNode == "" {
		c.Logger.Printf("scheduler deferred reason=no-feasible-node pod=%s uid=%s", pod.Name, pod.UID)
		return nodes, nil, nil
	}
	// kirim binding ke kube
	if err := c.bindPod(ctx, pod, targetNode, reqs); err != nil {
		return nodes, nil, nil
	}
	// update kondisi node untuk pod berikutnya di siklus ini
	nodes = policy.AddNodeAllocation(nodes, targetNode, reqs)
	podCounts[targetNode]++
	c.Logger.Printf("scheduler bound pod=%s uid=%s node=%s score=%.6f scores=%v",
		pod.Name, pod.UID, targetNode, scores[targetNode], scores)
	return nodes, &BoundPodResult{Pod: pod.Name, Node: targetNode}, nil
}

func (c *Controller) ReconcileScheduler(ctx context.Context) ([]BoundPodResult, error) {
	// ambil deployment workload
	dep, err := c.Client.AppsV1().Deployments(c.Namespace).Get(ctx, c.Name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	// list all pods
	allPods, err := c.listAllPods(ctx)
	if err != nil {
		return nil, err
	}
	// filter pods sesuai workload target
	pods, err := c.filterWorkloadPods(dep, allPods)
	if err != nil {
		return nil, err
	}
	c.logReadinessIfChanged(dep, pods)

	// cari pending pods
	unscheduled, extra := c.pendingPods(pods)
	if len(unscheduled) == 0 {
		// kalau gada, stop
		return nil, nil
	}
	// ambil state masing-masing node
	snapshotStarted := time.Now()
	nodes, kNodes, err := c.nodesSnapshot(ctx, allPods, extra)
	c.logDecisionTiming("scheduler_snapshot", snapshotStarted, "")
	if err != nil {
		return nil, err
	}

	// hitung pod di tiap node dan total replika
	// fungsinya adalah untuk menentukan porsi pod di masing-masing node
	podCounts, totalReplicas := c.computePodCounts(dep, pods, extra)
	var bound []BoundPodResult
	// untuk tiap pod yang belum di-schedule, schedule one at a time
	for _, pod := range unscheduled {
		var result *BoundPodResult
		nodes, result, err = c.scheduleOnePod(ctx, pod, nodes, kNodes, podCounts, totalReplicas)
		if err != nil {
			return bound, err
		}
		if result != nil {
			bound = append(bound, *result)
		}
	}
	return bound, nil
}
