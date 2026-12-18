#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
profile="${MINIKUBE_PROFILE:-go-lab}"
namespace=stream-analytics
image=simple-service:1.2

minikube -p "$profile" addons enable metrics-server
minikube -p "$profile" addons enable ingress
minikube -p "$profile" kubectl -- -n ingress-nginx rollout status deployment/ingress-nginx-controller --timeout=180s

docker build -t "$image" .
minikube -p "$profile" image load "$image"
minikube -p "$profile" kubectl -- apply -f k8s/namespace.yaml
helm --kube-context "$profile" upgrade --install redis \
  oci://registry-1.docker.io/bitnamicharts/redis --version 28.3.16 \
  -n "$namespace" -f deploy/helm-redis-values.yaml --wait --timeout 5m

minikube -p "$profile" kubectl -- apply \
  -f k8s/configmap.yaml -f k8s/deployment.yaml -f k8s/service.yaml \
  -f k8s/ingress.yaml -f k8s/hpa.yaml
minikube -p "$profile" kubectl -- -n "$namespace" rollout status deployment/simple-service --timeout=180s
minikube -p "$profile" kubectl -- -n "$namespace" get deploy,pods,svc,ingress,hpa
