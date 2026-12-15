# Rendered manifests

What the campaign runner applied for every method, rendered with `--plan-only`.
Files are numbered in apply order and `ue-payload.json` is the phase plan for
the UE host. See [experiments/README.md](../../experiments/README.md) for the commands.

`-local` is RAN-only: each UE sends to the Envoy ingress of its own site
(NodePorts 31801-31803, `offloader/envoy-ingress.yaml`), and Envoy forwards only
to ready Pods on that node. The route list comes from `offloader/` running in
`local-only` mode (see the root README). "Runner name" is the name the campaign
runner uses for the same method; the folders under
[dataset/](../../dataset/README.md) are named like the folders below.

| Folder | Scheduler | Autoscaler | Runner name |
|---|---|---|---|
| `scaling/cpu-hpa` | default | CPU | `baseline` |
| `scaling/slo-hpa` | default | SLO | `proposed` |
| `mobility/default-scheduler-local` | default | none, 9 fixed replicas | `baseline-local` |
| `mobility/mobility-scheduler-local` | mobility | none, 9 fixed replicas | `proposed-local` |
| `joint/default-scheduler-cpu-hpa-local` | default | CPU | `baseline-local` |
| `joint/mobility-scheduler-slo-hpa-local` | mobility | SLO | `proposed-local` |

All Pods in `scaling/` run on core-5g.
