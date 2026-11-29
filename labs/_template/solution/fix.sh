#!/bin/sh
# Reference solution: the fix a learner would make. CI runs it with KUBECONFIG set.
set -eu
kubectl -n demo describe pod -l app=web | grep -m1 FailedScheduling || true
kubectl -n demo set resources deployment/web -c web --requests=cpu=250m
kubectl -n demo rollout status deployment/web --timeout=60s
