#!/usr/bin/env bash
# One command to a running local LabCluster on a Linux or macOS machine you control:
# binaries, Postgres (Docker), a host cluster (kwokctl), the learner shell user, the server.
# Dev mode gives learners a shell on this machine: never expose it to untrusted users.
set -euo pipefail
cd "$(dirname "$0")/.."
BIN=${BIN:-$PWD/bin}
[ -x "$BIN/kwokctl" ] || hack/fetch-bins.sh "$BIN"
go build -o "$BIN/labcluster" ./cmd/labcluster

# Postgres: the Neon branch in .env.local (written by `neon env pull` / `neon deploy`) when
# there is one, else a local container. The app reads DATABASE_URL either way.
if [ -f .env.local ] && grep -q '^DATABASE_URL=' .env.local; then
  set -a; . ./.env.local; set +a
  echo "using Neon branch ${NEON_BRANCH:-?} from .env.local"
elif ! docker ps --format '{{.Names}}' | grep -q '^labcluster-pg$'; then
  docker run -d --name labcluster-pg -p 127.0.0.1:5432:5432 \
    -e POSTGRES_USER=labcluster -e POSTGRES_HOST_AUTH_METHOD=trust postgres:18 >/dev/null
  until docker exec labcluster-pg pg_isready -q; do sleep 1; done
fi

if ! "$BIN/kwokctl" get clusters | grep -qx host; then
  "$BIN/kwokctl" create cluster --name host --runtime binary \
    --kube-apiserver-binary "$BIN/kube-apiserver" --kube-scheduler-binary "$BIN/kube-scheduler" \
    --kube-controller-manager-binary "$BIN/kube-controller-manager" --etcd-binary "$BIN/etcd" \
    --kwok-controller-binary "$BIN/kwok" --kubeconfig "" --wait 60s
fi
"$BIN/kwokctl" get kubeconfig --name host > "$BIN/host.kubeconfig"

if [ "$(id -u)" = 0 ] && ! id learner >/dev/null 2>&1; then
  useradd -m -s /bin/bash learner
fi

exec "$BIN/labcluster" dev --bin-dir "$BIN" --labs labs --host-kubeconfig "$BIN/host.kubeconfig" --crd deploy/base/labsession-crd.yaml "$@"
