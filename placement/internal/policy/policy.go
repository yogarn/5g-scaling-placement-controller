package policy

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type Node struct {
	Name           string
	Capacity       map[string]float64
	Allocated      map[string]float64
	CPUUtilization float64
	ArrivalRate    float64
	TelemetryFresh bool
	Ready          bool
}

func cloneNodeWithDelta(node Node, requests map[string]float64) Node {
	alloc := make(map[string]float64, len(node.Allocated)+len(requests))
	for k, v := range node.Allocated {
		alloc[k] = v
	}
	for k, req := range requests {
		v := alloc[k] + req
		if v < 0 {
			v = 0
		}
		alloc[k] = v
	}
	node.Allocated = alloc
	return node
}

// tambah cpu dan ram yg dipesan di satu node
// ini di salinan aja, data aslinya ga berubah
func AddNodeAllocation(nodes []Node, nodeName string, requests map[string]float64) []Node {
	out := make([]Node, len(nodes))
	for i, n := range nodes {
		if n.Name == nodeName {
			out[i] = cloneNodeWithDelta(n, requests)
		} else {
			out[i] = n
		}
	}
	return out
}

// kebalikannya: kurangi cpu dan ram yg dipesan di satu node
// dipakai descheduler buat simulasi pod dikeluarin
func SubtractNodeAllocation(nodes []Node, nodeName string, requests map[string]float64) []Node {
	neg := make(map[string]float64, len(requests))
	for k, v := range requests {
		neg[k] = -v
	}
	return AddNodeAllocation(nodes, nodeName, neg)
}

func finiteNonNeg(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}

func freeCPU(n Node) float64 {
	return n.Capacity["cpu"] - n.Allocated["cpu"]
}

// dipakai scheduler dan descheduler
// semua node diskor, krn descheduler butuh skor node asal walau node nya ga feasible
func RankNodes(nodes []Node, requests map[string]float64, podCounts map[string]int, totalReplicas int, qMin float64) (map[string]float64, bool, error) {
	// ini safety net aja
	// return kalau ada angka yang ga masuk akal, cth: negatif
	if len(nodes) == 0 || len(requests) == 0 {
		return nil, false, fmt.Errorf("missing node or request data")
	}
	for k, v := range requests {
		if !finiteNonNeg(v) {
			return nil, false, fmt.Errorf("invalid request for %s", k)
		}
	}
	if !finiteNonNeg(qMin) {
		return nil, false, fmt.Errorf("invalid q_min")
	}

	totalArrival := 0.0
	allFresh := true
	// untuk tiap node
	for _, n := range nodes {
		if math.IsNaN(n.CPUUtilization) || math.IsInf(n.CPUUtilization, 0) || n.CPUUtilization < 0 || n.CPUUtilization > 1 {
			return nil, false, fmt.Errorf("invalid CPU utilization for node %s", n.Name)
		}
		if !finiteNonNeg(n.ArrivalRate) {
			return nil, false, fmt.Errorf("invalid arrival rate for node %s", n.Name)
		}
		for _, m := range []map[string]float64{n.Capacity, n.Allocated} {
			for k, v := range m {
				if !finiteNonNeg(v) {
					return nil, false, fmt.Errorf("invalid resource quantity %s on node %s", k, n.Name)
				}
			}
		}
		// cek status fresh telemetry
		// data terakhir tdk lebih dari 15 detik/stale
		if !n.TelemetryFresh {
			allFresh = false
		}
		// tambahkan total requests dari node skrg ke total keseluruahn requests
		totalArrival += n.ArrivalRate
	}
	// another safety net
	if math.IsNaN(totalArrival) || math.IsInf(totalArrival, 0) {
		return nil, false, fmt.Errorf("invalid total arrival rate")
	}
	// safety biar ga membagi dengan nol (porsi pod)
	if totalReplicas <= 0 {
		return map[string]float64{}, false, nil
	}

	// syarat telemetry valid
	// fresh dan minimal ada 1 rps secara total dari semua node
	rTotal := float64(totalReplicas)
	telemetryValid := allFresh && totalArrival >= qMin && totalArrival > 0

	scores := make(map[string]float64, len(nodes))
	// kalau telemetry invalid, score purely based on porsi pod aja
	// sehingga ketika data requests tidak ada, ini akan meratakan pod ke semua node
	if !telemetryValid {
		for _, n := range nodes {
			scores[n.Name] = -float64(podCounts[n.Name]) / rTotal
		}
		return scores, false, nil
	}

	// fungsi scoring nya
	// porsi requests di node tersebut, dikurangi dengan porsi pod nya
	for _, n := range nodes {
		scores[n.Name] = n.ArrivalRate/totalArrival - float64(podCounts[n.Name])/rTotal
	}
	return scores, true, nil
}

// ambil skor tertinggi; kalau seri: sisa cpu terbesar, lalu urutan nama
func pickBestNode(candidates []Node, scores map[string]float64) string {
	bestName := ""
	bestScore := math.Inf(-1)
	bestFreeCPU := math.Inf(-1)
	for _, n := range candidates {
		score, ok := scores[n.Name]
		if !ok {
			continue
		}
		fc := freeCPU(n)
		if bestName == "" ||
			score > bestScore ||
			(score == bestScore && (fc > bestFreeCPU || (fc == bestFreeCPU && n.Name < bestName))) {
			bestName = n.Name
			bestScore = score
			bestFreeCPU = fc
		}
	}
	return bestName
}

func filterNodes(nodes []Node, requests map[string]float64, saturation float64, exclude string, allowed map[string]bool) []Node {
	feasible := make([]Node, 0, len(nodes))
	for _, n := range nodes {
		// kalau ga diizinkan manifest pod atau node ga Ready, skip
		if n.Name == exclude || (allowed != nil && !allowed[n.Name]) || !n.Ready {
			continue
		}
		// kalau udah saturated, skip
		if n.CPUUtilization >= saturation {
			continue
		}
		// kalau udah gapunya ruang untuk pod baru, skip
		if !hasRoomFor(n, requests) {
			continue
		}
		// kalau masih bisa, add ke feasible, lanjut scoring
		feasible = append(feasible, n)
	}
	return feasible
}

// sisa = kapasitas node - yg udah dipesan (requests)
// cpu dan ram dua duanya harus cukup
func hasRoomFor(n Node, requests map[string]float64) bool {
	for key, req := range requests {
		free := n.Capacity[key] - n.Allocated[key]
		if req > 0 && free+1e-9 < req {
			return false
		}
	}
	return true
}

func scoresOf(candidates []Node, scores map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(candidates))
	for _, n := range candidates {
		if score, ok := scores[n.Name]; ok {
			out[n.Name] = score
		}
	}
	return out
}

// dari skor yg udah dihitung, cari yg feasible dan terbaik
func pickFeasibleDestination(nodes []Node, scores map[string]float64, requests map[string]float64, saturation float64, exclude string, allowed map[string]bool) (string, map[string]float64) {
	// eliminasi node yg ga layak, walaupun skor nya bagus (misal karena saturation)
	candidates := filterNodes(nodes, requests, saturation, exclude, allowed)
	candidateScores := scoresOf(candidates, scores)
	if len(candidateScores) == 0 {
		return "", candidateScores
	}
	// pilih skor terbaik
	return pickBestNode(candidates, candidateScores), candidateScores
}

// ada dua tahap: filtering dan scoring
func ScoreCandidateNode(nodes []Node, requests map[string]float64, podCounts map[string]int, totalReplicas int, saturation float64, qMin float64, exclude string, allowed map[string]bool) (string, map[string]float64, error) {
	if math.IsNaN(saturation) || math.IsInf(saturation, 0) || saturation <= 0 || saturation > 1 {
		return "", nil, fmt.Errorf("invalid cpu saturation")
	}
	// filtering
	candidates := filterNodes(nodes, requests, saturation, exclude, allowed)
	if len(candidates) == 0 {
		return "", map[string]float64{}, nil
	}
	// scoring
	scores, _, err := RankNodes(nodes, requests, podCounts, totalReplicas, qMin)
	if err != nil {
		return "", nil, err
	}
	// hanya consider nodes yg feasible saja untuk penentuan target
	candidateScores := scoresOf(candidates, scores)
	if len(candidateScores) == 0 {
		return "", candidateScores, nil
	}
	// pilih dengan score tertinggi sbg target
	return pickBestNode(candidates, candidateScores), candidateScores, nil
}

type DescheduleCandidate struct {
	Source           string
	Destination      string
	Delta            float64
	SourceScore      float64
	DestinationScore float64
}

// kalau satu pod dikeluarin dari node skrg, bagusnya taruh mana?
func SelectDescheduleCandidate(nodes []Node, requests map[string]float64, counts map[string]int, saturation float64, qMin, minImprovement float64, allowed map[string]bool) (*DescheduleCandidate, error) {
	if math.IsNaN(saturation) || math.IsInf(saturation, 0) || saturation <= 0 || saturation > 1 {
		return nil, fmt.Errorf("invalid cpu saturation")
	}
	if !finiteNonNeg(minImprovement) {
		return nil, fmt.Errorf("invalid min_improvement")
	}
	// siapin node yg punya pods
	var occupied []string
	totalPods := 0
	for name, count := range counts {
		if count > 0 {
			occupied = append(occupied, name)
			totalPods += count
		}
	}
	// disort karena pembacaan map di go random bgt
	sort.Strings(occupied)

	// cek data dulu
	// kalau data ga beres, skip
	// beda dgn scheduler yg masih keep going dgn skor porsi pod
	// kalau ga gini, setiap telemetry stale, descheduler akan sibuk meratakan pod
	_, telemetryValid, err := RankNodes(nodes, requests, counts, totalPods, qMin)
	if err != nil {
		return nil, err
	}
	if totalPods <= 0 || !telemetryValid {
		return nil, nil
	}

	var best *DescheduleCandidate
	// loop untuk setiap node asal
	for _, source := range occupied {
		postCounts := make(map[string]int, len(counts))
		// simulasikan dulu pod nya dikeluarin dari node skrg
		for name, count := range counts {
			if name == source {
				count--
			}
			if count > 0 {
				postCounts[name] = count
			}
		}
		placementNodes := SubtractNodeAllocation(nodes, source, requests)

		// rank kembali semua node dgn posisi pod yang udah dikeluarkan
		postRanked, postValid, err := RankNodes(placementNodes, requests, postCounts, totalPods, qMin)
		if err != nil {
			return nil, err
		}
		if !postValid {
			continue
		}
		// ambil skor node asal
		sourceScore := math.Inf(-1)
		if score, ok := postRanked[source]; ok {
			sourceScore = score
		}
		// ambil skor node tujuan terbaik yg masih feasible
		dest, _ := pickFeasibleDestination(placementNodes, postRanked, requests, saturation, "", allowed)
		if dest == "" || dest == source {
			continue
		}
		destScore := postRanked[dest]
		// cek delta
		delta := destScore - sourceScore
		if delta < minImprovement {
			continue
		}
		// update delta terbaik untuk semua node
		if best == nil || delta > best.Delta ||
			(delta == best.Delta && (source < best.Source || (source == best.Source && dest < best.Destination))) {
			best = &DescheduleCandidate{
				Source:           source,
				Destination:      dest,
				Delta:            delta,
				SourceScore:      sourceScore,
				DestinationScore: destScore,
			}
		}
	}
	// return best node asal -> node tujuan
	// berdasarkan perbaikan/delta
	return best, nil
}

func matchNodeSelectorRequirement(req corev1.NodeSelectorRequirement, val string, exists bool) (bool, error) {
	inValues := false
	for _, v := range req.Values {
		if v == val {
			inValues = true
			break
		}
	}
	switch req.Operator {
	case corev1.NodeSelectorOpIn:
		return exists && inValues, nil
	case corev1.NodeSelectorOpNotIn:
		return !exists || !inValues, nil
	case corev1.NodeSelectorOpExists:
		return exists, nil
	case corev1.NodeSelectorOpDoesNotExist:
		return !exists, nil
	case corev1.NodeSelectorOpGt, corev1.NodeSelectorOpLt:
		if !exists || len(req.Values) != 1 {
			return false, nil
		}
		lhs, err1 := strconv.ParseInt(val, 10, 64)
		rhs, err2 := strconv.ParseInt(req.Values[0], 10, 64)
		if err1 != nil || err2 != nil {
			return false, nil
		}
		if req.Operator == corev1.NodeSelectorOpGt {
			return lhs > rhs, nil
		}
		return lhs < rhs, nil
	default:
		return false, fmt.Errorf("unknown nodeSelector operator %q", req.Operator)
	}
}

func toleratesTaint(tolerations []corev1.Toleration, taint corev1.Taint) bool {
	for _, tol := range tolerations {
		if tol.Effect != "" && tol.Effect != taint.Effect {
			continue
		}
		if tol.Key == "" && tol.Operator == corev1.TolerationOpExists {
			return true
		}
		if tol.Key != taint.Key {
			continue
		}
		if tol.Operator == corev1.TolerationOpExists {
			return true
		}
		if (tol.Operator == "" || tol.Operator == corev1.TolerationOpEqual) && tol.Value == taint.Value {
			return true
		}
	}
	return false
}

func PodFitsNodeConstraints(spec corev1.PodSpec, node *corev1.Node) (bool, error) {
	if node == nil {
		return false, nil
	}
	for _, c := range spec.TopologySpreadConstraints {
		if c.WhenUnsatisfiable == corev1.DoNotSchedule {
			return false, fmt.Errorf("hard topologySpreadConstraints are not supported by mec-placement-scheduler")
		}
	}
	for k, v := range spec.NodeSelector {
		if node.Labels[k] != v {
			return false, nil
		}
	}
	if spec.Affinity != nil {
		if spec.Affinity.PodAffinity != nil || spec.Affinity.PodAntiAffinity != nil {
			return false, fmt.Errorf("podAffinity and podAntiAffinity are not supported by mec-placement-scheduler")
		}
		if na := spec.Affinity.NodeAffinity; na != nil && na.RequiredDuringSchedulingIgnoredDuringExecution != nil {
			terms := na.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms
			if len(terms) == 0 {
				return false, nil
			}
			termMatched := false
			for _, term := range terms {
				if len(term.MatchExpressions) == 0 && len(term.MatchFields) == 0 {
					continue
				}
				allOK := true
				for _, expr := range term.MatchExpressions {
					val, exists := node.Labels[expr.Key]
					ok, err := matchNodeSelectorRequirement(expr, val, exists)
					if err != nil {
						return false, err
					}
					if !ok {
						allOK = false
						break
					}
				}
				if !allOK {
					continue
				}
				for _, field := range term.MatchFields {
					if field.Key != "metadata.name" {
						return false, fmt.Errorf("unsupported nodeAffinity matchFields key %q", field.Key)
					}
					ok, err := matchNodeSelectorRequirement(field, node.Name, true)
					if err != nil {
						return false, err
					}
					if !ok {
						allOK = false
						break
					}
				}
				if allOK {
					termMatched = true
					break
				}
			}
			if !termMatched {
				return false, nil
			}
		}
	}
	for _, taint := range node.Spec.Taints {
		if taint.Effect == corev1.TaintEffectNoSchedule || taint.Effect == corev1.TaintEffectNoExecute {
			if !toleratesTaint(spec.Tolerations, taint) {
				return false, nil
			}
		}
	}
	return true, nil
}

func PodRequests(spec corev1.PodSpec) (map[string]float64, error) {
	if spec.Resources != nil {
		return nil, fmt.Errorf("pod-level resources are not supported for request accounting")
	}
	total := make(map[string]float64)
	for _, c := range spec.Containers {
		for k, q := range c.Resources.Requests {
			total[string(k)] += q.AsApproximateFloat64()
		}
	}
	for _, ic := range spec.InitContainers {
		if ic.RestartPolicy != nil && *ic.RestartPolicy == corev1.ContainerRestartPolicyAlways {
			return nil, fmt.Errorf("restartable init containers are not supported for request accounting")
		}
		for k, q := range ic.Resources.Requests {
			key := string(k)
			val := q.AsApproximateFloat64()
			if val > total[key] {
				total[key] = val
			}
		}
	}
	for k, q := range spec.Overhead {
		total[string(k)] += q.AsApproximateFloat64()
	}
	return total, nil
}

func SelectorMatches(selector *metav1.LabelSelector, labels map[string]string) (bool, error) {
	if selector == nil {
		return false, nil
	}
	for k, v := range selector.MatchLabels {
		if labels[k] != v {
			return false, nil
		}
	}
	for _, term := range selector.MatchExpressions {
		val, exists := labels[term.Key]
		inValues := false
		for _, candidate := range term.Values {
			if candidate == val {
				inValues = true
				break
			}
		}
		var matched bool
		switch term.Operator {
		case metav1.LabelSelectorOpIn:
			matched = exists && inValues
		case metav1.LabelSelectorOpNotIn:
			matched = !exists || !inValues
		case metav1.LabelSelectorOpExists:
			matched = exists
		case metav1.LabelSelectorOpDoesNotExist:
			matched = !exists
		default:
			return false, fmt.Errorf("unknown label selector operator %q", term.Operator)
		}
		if !matched {
			return false, nil
		}
	}
	return true, nil
}
