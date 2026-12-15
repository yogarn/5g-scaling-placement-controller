# Open5GS changes

These are the changes I made on top of the base testbed
([rayhanegar/Open5GS-Testbed](https://github.com/rayhanegar/Open5GS-Testbed),
`open5gs/open5gs-k3s-calico`). Only the added or changed parts are here.

| File | What it does |
|---|---|
| `user-plane/upf-gnb-2.yaml`, `user-plane/upf-gnb-3.yaml` | local UPF for gnb-2 and gnb-3 (one DNN each, fixed Calico address) |
| `patches/smf-dnn-excerpt.yaml` | the UPF and session entries added to the SMF config (excerpt, not applied directly) |
| `patches/svc-amf-metrics.yaml` | adds the `metrics` port to the AMF Service |
| `patches/svc-smf-externalip.yaml` | adds `externalIPs` to the SMF Service so the UE Collector can read `/pdu-info` |

| Site | UPF | Address | DNN | UE subnet |
|---|---|---|---|---|
| gnb-1 | `upf-edge-icn-2-0` (already in the cluster) | 172.16.30.11 | `mec.icn-2.testbed` | 172.16.50.0/24 |
| gnb-2 | `upf-gnb-2` | 172.16.20.70 | `embb.gnb2.testbed` | 10.63.1.0/24 |
| gnb-3 | `upf-gnb-3` | 172.16.20.200 | `embb.gnb3.testbed` | 10.64.1.0/24 |
