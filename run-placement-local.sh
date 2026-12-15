#!/usr/bin/env bash
# Mobility placement comparison, the two RAN-only methods reported in the thesis, 24 UEs. Settings: experiments/campaign.py PROFILES['vertical-mobility-local'].
# Optional: --plan-only DIRECTORY renders the plan without touching the cluster.
set -euo pipefail
exec "$(dirname "$0")/experiments/vertical_campaign.sh" vertical-mobility-local vertical_mobility "$@"
