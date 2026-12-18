#!/usr/bin/env bash
set -euo pipefail

profile="${MINIKUBE_PROFILE:-go-lab}"
minikube start -p "$profile" --driver=docker --cpus=2 --memory=4096 --nodes=1
minikube -p "$profile" kubectl -- get nodes -o wide
