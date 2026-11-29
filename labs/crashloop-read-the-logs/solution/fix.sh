#!/bin/sh
# Reference solution: reference the existing Secret key from the env var, then wait for the rollout.
set -eu
kubectl -n shop set env deployment/orders-api --from=secret/orders-db --prefix=DATABASE_ 2>/dev/null
kubectl -n shop rollout status deployment/orders-api --timeout=60s
