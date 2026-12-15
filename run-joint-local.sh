#!/usr/bin/env bash
# Joint scaling and placement, the two RAN-only methods reported in the thesis, 7 phases. Settings: experiments/campaign.py PROFILES['vertical-joint-local'].
# Optional: --plan-only DIRECTORY renders the plan without touching the cluster.
set -euo pipefail
exec "$(dirname "$0")/experiments/vertical_campaign.sh" vertical-joint-local vertical_joint_full "$@"
