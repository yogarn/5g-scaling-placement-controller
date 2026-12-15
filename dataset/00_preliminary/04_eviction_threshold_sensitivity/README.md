# Eviction threshold sensitivity

Mobility scheduler and descheduler on the placement experiment (9 Pods, same UE movement) with three values of the minimum score improvement (delta) that the descheduler requires before it evicts a Pod. All other settings are identical. 0.05 is the value used in the experiments.

| Directory | Content |
|---|---|
| `delta_0.05/` | `edge_only/`: copy of `02_placement_fixed_replicas/mobility-scheduler-local/r1` |
| `delta_0.10/` | `edge_only/`: the same method with threshold 0.10 |
| `delta_0/` | `edge_only/`: the same method without a threshold (2026-12-14; RAN-only, one run). Run with `min_improvement: 1.0e-06` rather than 0: the descheduler evicts when `delta >= min_improvement`, so 0 would also evict on exact ties. Same code (c1b1793), images and settings as the final runs; only `min_improvement` differs. The RAN-only run needed one infrastructure retry (offloader port-forward refused during cleanup). Only valid attempts are stored here. Written as 0.00 in the thesis. |
