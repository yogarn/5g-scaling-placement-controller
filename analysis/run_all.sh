#!/usr/bin/env bash
# Run all per-arm analysis scripts on one arm folder.
# Usage: bash run_all.sh <arm folder> [phase number for the 15 s windows, default 4]
set -e
ARM="$(realpath "$1")"; PHASE="${2:-4}"
cd "$(dirname "$0")"
for s in violation_total violation_per_phase t90_total t90_per_phase failed_requests unsent_requests \
         pods_end_of_phase pods_mean_per_phase pod_minutes serving_location offload_share_per_phase \
         phase_summary server_timing pod_ready_time stuck_ues cpu_throttling; do
  echo; echo "=== $s"; python3 "$s.py" "$ARM"
done
if [ -e "$ARM/hpa-status.jsonl" ] || [ -e "$ARM/hpa-status.jsonl.gz" ]; then
  echo; echo "=== hpa_replicas_per_15s (phase $PHASE)"; python3 hpa_replicas_per_15s.py "$ARM" "$PHASE"
fi
echo; echo "=== violation_per_15s (phase $PHASE)"; python3 violation_per_15s.py "$ARM" "$PHASE"
