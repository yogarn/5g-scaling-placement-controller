# Cluster-Wide Core Anchors Experiment Summary (`clusterwide_core_20261215`)

Generated UTC: `2026-12-15T01:49:10Z`

## tc 5 ms One-Way Verification (`mec-campaign-reserved` Pool)

| Path | Before tc median RTT (ms) | After tc median RTT (ms) | Added RTT (ms) |
|---|---:|---:|---:|
| gnb-2 Pod -> gnb-3 Pod | 0.828 | 11.168 | +10.340 |
| gnb-2 Pod -> core-5g Pod | 1.006 | 10.965 | +9.959 |
| gnb-2 Pod -> gnb-2 Pod (same node) | 0.228 | 0.225 | -0.003 |

## Core-Backend Scaling Log (`mec-placement-pedestrian-detection-core`)

```
[2026-12-15T01:05:56Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 0
[2026-12-15T01:06:33Z] Confirmed 0 mec-placement-pedestrian-detection-core Pods remaining.
[2026-12-15T01:06:38Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 3
[2026-12-15T01:06:45Z] Confirmed 3/3 mec-placement-pedestrian-detection-core Pods Ready.
[2026-12-15T01:08:25Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 0
[2026-12-15T01:09:01Z] Confirmed 0 mec-placement-pedestrian-detection-core Pods remaining.
[2026-12-15T01:09:26Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 3
[2026-12-15T01:09:30Z] Confirmed 3/3 mec-placement-pedestrian-detection-core Pods Ready.
[2026-12-15T01:10:28Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 0
[2026-12-15T01:11:07Z] Confirmed 0 mec-placement-pedestrian-detection-core Pods remaining.
[2026-12-15T01:11:34Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 0
[2026-12-15T01:11:34Z] Confirmed 0 mec-placement-pedestrian-detection-core Pods remaining.
[2026-12-15T01:11:38Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 0
[2026-12-15T01:11:38Z] Confirmed 0 mec-placement-pedestrian-detection-core Pods remaining.
[2026-12-15T01:11:42Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 0
[2026-12-15T01:11:42Z] Confirmed 0 mec-placement-pedestrian-detection-core Pods remaining.
[2026-12-15T01:11:45Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 3
[2026-12-15T01:11:52Z] Confirmed 3/3 mec-placement-pedestrian-detection-core Pods Ready.
[2026-12-15T01:12:51Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 0
[2026-12-15T01:13:30Z] Confirmed 0 mec-placement-pedestrian-detection-core Pods remaining.
[2026-12-15T01:13:31Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 0
[2026-12-15T01:13:31Z] Confirmed 0 mec-placement-pedestrian-detection-core Pods remaining.
[2026-12-15T01:14:55Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 0
[2026-12-15T01:14:55Z] Confirmed 0 mec-placement-pedestrian-detection-core Pods remaining.
[2026-12-15T01:15:53Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 0
[2026-12-15T01:15:53Z] Confirmed 0 mec-placement-pedestrian-detection-core Pods remaining.
[2026-12-15T01:15:54Z] Scaling deployment/mec-placement-pedestrian-detection-core in services to 0
[2026-12-15T01:15:54Z] Confirmed 0 mec-placement-pedestrian-detection-core Pods remaining.
```

## Experiment: `placement`

- `nr-gnb` start times unchanged across run: `True`
- Ready Service endpoints verified before/during traffic (first snapshot counts): `{'core-5g': 3, 'gnb1': 1, 'gnb-2': 1, 'gnb-3': 1}`

### `placement` / `baseline`

- UE request URLs observed (Envoy port hits = `0`): `['http://10.34.210.3:30234/detect', 'http://10.34.211.157:30234/detect', 'http://10.34.211.196:30234/detect']`

| Phase | gnb-1 p90 / viol / fail | gnb-2 p90 / viol / fail | gnb-3 p90 / viol / fail | Phase p90 (ms) | Phase SLO viol | Phase fail / att | Own / Other-AN / Core share (served) | End-of-phase Pods (static+dynamic) | TW mean Pods |
|---|---|---|---|---:|---:|---:|---|---|---:|
| phase_01 | 200.7 ms / 11.00% / 0 | 169.0 ms / 10.48% / 0 | 186.8 ms / 10.56% / 0 | 178.7 | 10.54% | 0/14400 | 16.5% / 27.9% / 55.6% | `core-5g:3+2 gnb1:1+0 gnb-2:1+0 gnb-3:1+1` | 9.00 |
| phase_02 | 157.2 ms / 10.17% / 0 | 205.1 ms / 10.68% / 0 | 148.7 ms / 9.97% / 0 | 186.1 | 10.48% | 0/14264 | 13.9% / 30.8% / 55.3% | `core-5g:3+2 gnb1:1+0 gnb-2:1+0 gnb-3:1+1` | 9.00 |
| phase_03 | 136.8 ms / 9.33% / 0 | 168.3 ms / 10.19% / 0 | 160.6 ms / 10.17% / 0 | 165.9 | 10.15% | 0/14327 | 11.7% / 32.0% / 56.3% | `core-5g:3+2 gnb1:1+0 gnb-2:1+0 gnb-3:1+1` | 9.00 |
| phase_04 | 787.0 ms / 10.67% / 0 | 1382.3 ms / 11.51% / 0 | 1396.3 ms / 11.50% / 0 | 1386.4 | 11.47% | 0/14270 | 14.2% / 30.2% / 55.6% | `core-5g:3+2 gnb1:1+0 gnb-2:1+0 gnb-3:1+1` | 9.00 |
| phase_05 | 1086.0 ms / 11.67% / 0 | 952.2 ms / 11.27% / 0 | 1017.6 ms / 11.67% / 0 | 1002.0 | 11.49% | 0/14286 | 16.2% / 27.8% / 56.0% | `core-5g:3+2 gnb1:1+0 gnb-2:1+0 gnb-3:1+1` | 9.00 |
| phase_06 | 538.1 ms / 11.33% / 0 | 653.7 ms / 11.78% / 0 | 554.4 ms / 11.16% / 0 | 590.4 | 11.32% | 0/14290 | 19.1% / 25.8% / 55.1% | `core-5g:3+2 gnb1:1+0 gnb-2:1+0 gnb-3:1+1` | 9.00 |
| phase_07 | 652.4 ms / 13.00% / 0 | 208.8 ms / 10.33% / 0 | 350.6 ms / 11.28% / 0 | 368.2 | 11.31% | 0/14320 | 21.7% / 23.6% / 54.7% | `core-5g:3+2 gnb1:1+0 gnb-2:1+0 gnb-3:1+1` | 9.00 |
| **Total** | 263.2 ms / 11.02% / 0 | 250.3 ms / 10.84% / 0 | 350.5 ms / 11.10% / 0 | **284.1** | **10.97%** | **0/100157** | **16.2% / 28.3% / 55.5%** | — | **9.00** |

**Descheduler evictions:**
- None

**UEs with >= 25 consecutive failures:**
- None

### `placement` / `proposed`

- UE request URLs observed (Envoy port hits = `0`): `['http://10.34.210.3:30988/detect', 'http://10.34.211.157:30988/detect', 'http://10.34.211.196:30988/detect']`

| Phase | gnb-1 p90 / viol / fail | gnb-2 p90 / viol / fail | gnb-3 p90 / viol / fail | Phase p90 (ms) | Phase SLO viol | Phase fail / att | Own / Other-AN / Core share (served) | End-of-phase Pods (static+dynamic) | TW mean Pods |
|---|---|---|---|---:|---:|---:|---|---|---:|
| phase_01 | 414.5 ms / 13.17% / 0 | 431.8 ms / 12.92% / 0 | 433.3 ms / 13.04% / 0 | 432.9 | 12.99% | 0/14400 | 26.8% / 40.1% / 33.1% | `core-5g:3+0 gnb1:1+0 gnb-2:1+1 gnb-3:1+2` | 8.96 |
| phase_02 | 182.1 ms / 10.83% / 0 | 141.4 ms / 9.89% / 0 | 131.6 ms / 9.53% / 0 | 140.1 | 9.84% | 0/14202 | 29.1% / 37.1% / 33.9% | `core-5g:3+0 gnb1:1+0 gnb-2:1+2 gnb-3:1+1` | 8.96 |
| phase_03 | 181.8 ms / 10.50% / 0 | 297.5 ms / 11.14% / 0 | 177.9 ms / 10.50% / 0 | 293.2 | 11.09% | 0/14332 | 39.8% / 26.6% / 33.6% | `core-5g:3+0 gnb1:1+0 gnb-2:1+3 gnb-3:1+0` | 8.96 |
| phase_04 | 188.0 ms / 10.33% / 0 | 236.1 ms / 10.83% / 0 | 157.9 ms / 10.19% / 0 | 210.3 | 10.63% | 0/14262 | 30.3% / 36.5% / 33.2% | `core-5g:3+0 gnb1:1+0 gnb-2:1+2 gnb-3:1+1` | 8.96 |
| phase_05 | 345.3 ms / 12.00% / 0 | 195.3 ms / 10.60% / 0 | 251.8 ms / 11.23% / 0 | 237.3 | 10.97% | 0/14324 | 27.4% / 40.0% / 32.7% | `core-5g:3+0 gnb1:1+0 gnb-2:1+2 gnb-3:1+1` | 9.00 |
| phase_06 | 615.3 ms / 12.17% / 0 | 378.6 ms / 10.89% / 0 | 403.9 ms / 11.18% / 0 | 414.8 | 11.15% | 0/14296 | 28.1% / 37.9% / 34.0% | `core-5g:3+0 gnb1:1+0 gnb-2:1+1 gnb-3:1+2` | 8.96 |
| phase_07 | 130.1 ms / 9.83% / 0 | 347.6 ms / 11.33% / 0 | 241.4 ms / 10.68% / 0 | 241.6 | 10.67% | 0/14220 | 39.6% / 26.6% / 33.7% | `core-5g:3+0 gnb1:1+0 gnb-2:1+0 gnb-3:1+3` | 8.96 |
| **Total** | 293.9 ms / 11.26% / 0 | 248.3 ms / 10.98% / 0 | 286.7 ms / 11.11% / 0 | **264.2** | **11.05%** | **0/100036** | **31.6% / 35.0% / 33.4%** | — | **8.96** |

**Descheduler evictions:**
| Timestamp | Pod | Source | Candidate Dest | Delta |
|---|---|---|---|---:|
| 2026/12/15 01:33:52.144124 | `mec-placement-pedestrian-detection-6dc4bb7f95-t2c4x` | `gnb1` | `gnb-3` | 0.122426 |
| 2026/12/15 01:35:52.288318 | `mec-placement-pedestrian-detection-6dc4bb7f95-2n8lk` | `gnb-3` | `gnb-2` | 0.463576 |
| 2026/12/15 01:37:52.348078 | `mec-placement-pedestrian-detection-6dc4bb7f95-5xg65` | `gnb-3` | `gnb-2` | 0.209605 |
| 2026/12/15 01:39:52.175214 | `mec-placement-pedestrian-detection-6dc4bb7f95-4c6tx` | `gnb-2` | `gnb-3` | 0.279146 |
| 2026/12/15 01:43:52.858234 | `mec-placement-pedestrian-detection-6dc4bb7f95-qvr8v` | `gnb-2` | `gnb-3` | 0.456522 |
| 2026/12/15 01:45:52.888294 | `mec-placement-pedestrian-detection-6dc4bb7f95-v4cw7` | `gnb-2` | `gnb-3` | 0.213805 |

**UEs with >= 25 consecutive failures:**
- None

