package controller

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/yogarn/5g-kubernetes-mec-controller/placement/internal/policy"
)

func isPodReady(pod *corev1.Pod) bool {
	if pod.DeletionTimestamp != nil {
		return false
	}
	for _, cond := range pod.Status.Conditions {
		if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

func isNodeReady(node *corev1.Node) bool {
	if node.Spec.Unschedulable {
		return false
	}
	for _, cond := range node.Status.Conditions {
		if cond.Type == corev1.NodeReady && cond.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

func (c *Controller) listAllPods(ctx context.Context) ([]corev1.Pod, error) {
	list, err := c.Client.CoreV1().Pods(corev1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

// ambil pod dinamis aplikasi aja
// sekalian bersihin temporary record yg udah ga perlu (udah punya node atau pod nya udah hilang)
func (c *Controller) filterWorkloadPods(dep *appsv1.Deployment, allPods []corev1.Pod) ([]*corev1.Pod, error) {
	var pods []*corev1.Pod
	activeUIDs, boundUIDs := make(map[string]bool, len(allPods)), make(map[string]bool, len(allPods))
	for i := range allPods {
		pod := &allPods[i]
		if pod.Namespace != c.Namespace || pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		matched, err := policy.SelectorMatches(dep.Spec.Selector, pod.Labels)
		if err != nil {
			return nil, err
		}
		if !matched {
			continue
		}
		pods = append(pods, pod)
		if uid := string(pod.UID); uid != "" {
			activeUIDs[uid] = true
			if pod.Spec.NodeName != "" {
				boundUIDs[uid] = true
			}
		}
	}
	c.mu.Lock()
	for uid := range c.inFlightBindings {
		if !activeUIDs[uid] || boundUIDs[uid] {
			delete(c.inFlightBindings, uid)
		}
	}
	c.mu.Unlock()
	return pods, nil
}

func (c *Controller) logReadinessIfChanged(dep *appsv1.Deployment, pods []*corev1.Pod) {
	replicas := int32(1)
	if dep.Spec.Replicas != nil {
		replicas = *dep.Spec.Replicas
	}
	ready, unscheduled := 0, 0
	placement := make(map[string]int)
	for _, pod := range pods {
		if isPodReady(pod) {
			ready++
		}
		if pod.Spec.NodeName == "" && pod.DeletionTimestamp == nil {
			unscheduled++
		}
		if pod.Spec.NodeName != "" {
			placement[pod.Spec.NodeName]++
		}
	}
	key := fmt.Sprintf("%d:%d:%d:%d:%v", replicas, len(pods), ready, unscheduled, placement)
	c.mu.Lock()
	changed := key != c.lastReadinessKey
	if changed {
		c.lastReadinessKey = key
	}
	c.mu.Unlock()
	if changed {
		c.Logger.Printf("workload readiness replicas=%d active=%d ready=%d unscheduled=%d placement=%v",
			replicas, len(pods), ready, unscheduled, placement)
	}
}

// data cpu wajib lengkap, kalau ga: error, siklus ini batal
// data request boleh kosong atau telat, nanti ditandai ga fresh
func (c *Controller) queryNodeTelemetry(ctx context.Context) (map[string]float64, map[string]float64, map[string]bool, error) {
	s := c.Settings
	cpu, err := c.Prometheus.PerNode(ctx, s.CPUUtilizationQuery, s.EligibleNodes)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("CPU utilization query requires one series per eligible node: %w", err)
	}
	mobility, fresh, err := c.Prometheus.PerNodeOptional(ctx, s.MobilityQuery, s.MobilityAgeQuery, s.EligibleNodes, s.TelemetryMaxAgeSeconds)
	if err != nil {
		return nil, nil, nil, err
	}
	return cpu, mobility, fresh, nil
}

// jumlahin requests semua pod per node, dari semua namespace
// plus pod yg msh di temporary record, tanpa dihitung dobel
func collectAllocatedResources(allPods []corev1.Pod, allocated map[string]map[string]float64, extra map[string]inFlightBinding) error {
	seenBoundUIDs := make(map[string]bool)
	for i := range allPods {
		pod := &allPods[i]
		node := pod.Spec.NodeName
		if _, ok := allocated[node]; !ok || pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		if pod.UID != "" {
			seenBoundUIDs[string(pod.UID)] = true
		}
		reqs, err := policy.PodRequests(pod.Spec)
		if err != nil {
			return err
		}
		for k, v := range reqs {
			allocated[node][k] += v
		}
	}
	for uid, binding := range extra {
		if nodeAlloc, ok := allocated[binding.node]; ok && !seenBoundUIDs[uid] {
			for k, v := range binding.requests {
				nodeAlloc[k] += v
			}
		}
	}
	return nil
}

func (c *Controller) buildPolicyNodes(eligibleKNodes map[string]*corev1.Node, allocated map[string]map[string]float64, cpu, mobility map[string]float64, fresh map[string]bool) ([]policy.Node, error) {
	nodes := make([]policy.Node, 0, len(c.Settings.EligibleNodes))
	for _, name := range c.Settings.EligibleNodes {
		kNode := eligibleKNodes[name]
		capMap := make(map[string]float64, len(kNode.Status.Allocatable))
		for k, q := range kNode.Status.Allocatable {
			capMap[string(k)] = q.AsApproximateFloat64()
		}
		if capMap["cpu"] <= 0 || capMap["memory"] <= 0 {
			return nil, fmt.Errorf("node %s lacks allocatable CPU or memory", name)
		}
		nodes = append(nodes, policy.Node{
			Name:           name,
			Capacity:       capMap,
			Allocated:      allocated[name],
			CPUUtilization: cpu[name],
			ArrivalRate:    mobility[name],
			TelemetryFresh: fresh[name],
			Ready:          isNodeReady(kNode),
		})
	}
	return nodes, nil
}

func (c *Controller) nodesSnapshot(ctx context.Context, allPods []corev1.Pod, extra map[string]inFlightBinding) ([]policy.Node, map[string]*corev1.Node, error) {
	// baca prometheus: cpu, rps per node,apakah masih fresh juga
	cpu, mobility, fresh, err := c.queryNodeTelemetry(ctx)
	if err != nil {
		return nil, nil, err
	}
	// get all node dari kubernetes api
	nodeList, err := c.Client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, err
	}
	// convert hasil list kube ke map yg bisa dicari by node name
	allNodes := make(map[string]*corev1.Node, len(nodeList.Items))
	for i := range nodeList.Items {
		allNodes[nodeList.Items[i].Name] = &nodeList.Items[i]
	}
	// pakai an-mec aja: gnb-1, gnb-2, dan gnb-3
	allocated := make(map[string]map[string]float64, len(c.Settings.EligibleNodes))
	eligibleKNodes := make(map[string]*corev1.Node, len(c.Settings.EligibleNodes))
	for _, name := range c.Settings.EligibleNodes {
		kNode, ok := allNodes[name]
		if !ok {
			return nil, nil, fmt.Errorf("eligible node %s missing from Kubernetes", name)
		}
		allocated[name] = make(map[string]float64)
		eligibleKNodes[name] = kNode
	}
	// jumlahkan pod requests ke masing-masing node, termasuk yg sedang binding
	// ini untuk fill used resource di masing-masing node
	if err := collectAllocatedResources(allPods, allocated, extra); err != nil {
		return nil, nil, err
	}
	// gabungin data resource dan mobility per node jadi satu
	nodes, err := c.buildPolicyNodes(eligibleKNodes, allocated, cpu, mobility, fresh)
	if err != nil {
		return nil, nil, err
	}
	return nodes, eligibleKNodes, nil
}

func allowedNodesForSpec(spec corev1.PodSpec, kNodes map[string]*corev1.Node) (map[string]bool, error) {
	allowed := make(map[string]bool, len(kNodes))
	for name, kNode := range kNodes {
		ok, err := policy.PodFitsNodeConstraints(spec, kNode)
		if err != nil {
			return nil, err
		}
		allowed[name] = ok
	}
	return allowed, nil
}
