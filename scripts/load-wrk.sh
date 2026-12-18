#!/usr/bin/env bash
# Compatibility entry point for the original project. This script runs ApacheBench.
set -euo pipefail

profile="${MINIKUBE_PROFILE:-go-lab}"
base_url="${1:-http://$(minikube -p "$profile" ip):30080}"
payload="$(mktemp)"
trap 'rm -f "$payload"' EXIT
printf '%s\n' '{"timestamp":0,"cpu":40,"rps":120}' > "$payload"
ab -k -n 60000 -c 200 -p "$payload" -T application/json "${base_url%/}/api/v1/metrics"
