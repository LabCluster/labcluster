#!/usr/bin/env bash
# Download the pinned binaries the KWOK provider, lab CI and dev mode need into a directory.
# Usage: hack/fetch-bins.sh [bin-dir]
# Linux (amd64 or arm64): upstream release binaries for the machine running it.
# macOS (arm64/amd64): Kubernetes has no official macOS server binaries, so the control plane
# comes from kwok-ci/k8s (the macOS builds kwokctl itself downloads by default); ttyd and a
# modern bash come from Homebrew.
set -euo pipefail
BIN=${1:-bin}
K8S=v1.34.2
ETCD=v3.6.4
KWOK=v0.7.0
TTYD=1.7.7
mkdir -p "$BIN"
cd "$BIN"
get() { echo "fetching $1"; curl -fsSLo "$1" "$2"; chmod +x "$1"; }

case "$(uname -s)" in
Linux)
  case "$(uname -m)" in x86_64) ARCH=amd64; TTYD_ARCH=x86_64 ;; aarch64|arm64) ARCH=arm64; TTYD_ARCH=aarch64 ;; *) echo "unsupported arch $(uname -m)" >&2; exit 1 ;; esac
  for c in kube-apiserver kube-scheduler kube-controller-manager kubectl; do
    get "$c" "https://dl.k8s.io/release/${K8S}/bin/linux/${ARCH}/${c}"
  done
  curl -fsSL "https://github.com/etcd-io/etcd/releases/download/${ETCD}/etcd-${ETCD}-linux-${ARCH}.tar.gz" \
    | tar xz --strip-components=1 "etcd-${ETCD}-linux-${ARCH}/etcd"
  get kwok    "https://github.com/kubernetes-sigs/kwok/releases/download/${KWOK}/kwok-linux-${ARCH}"
  get kwokctl "https://github.com/kubernetes-sigs/kwok/releases/download/${KWOK}/kwokctl-linux-${ARCH}"
  get ttyd    "https://github.com/tsl0922/ttyd/releases/download/${TTYD}/ttyd.${TTYD_ARCH}"
  ;;
Darwin)
  case "$(uname -m)" in arm64) ARCH=arm64 ;; x86_64) ARCH=amd64 ;; *) echo "unsupported arch $(uname -m)" >&2; exit 1 ;; esac
  for c in kube-apiserver kube-scheduler kube-controller-manager; do
    get "$c" "https://github.com/kwok-ci/k8s/releases/download/${K8S}-kwok.0-darwin-${ARCH}/${c}"
  done
  get kubectl "https://dl.k8s.io/release/${K8S}/bin/darwin/${ARCH}/kubectl"
  tmp=$(mktemp -d)
  curl -fsSLo "$tmp/etcd.zip" "https://github.com/etcd-io/etcd/releases/download/${ETCD}/etcd-${ETCD}-darwin-${ARCH}.zip"
  unzip -qjo "$tmp/etcd.zip" "etcd-${ETCD}-darwin-${ARCH}/etcd" -d .
  rm -rf "$tmp"
  get kwok    "https://github.com/kubernetes-sigs/kwok/releases/download/${KWOK}/kwok-darwin-${ARCH}"
  get kwokctl "https://github.com/kubernetes-sigs/kwok/releases/download/${KWOK}/kwokctl-darwin-${ARCH}"
  xattr -d com.apple.quarantine ./* 2>/dev/null || true
  # ttyd publishes no macOS binary; macOS's /bin/bash is 3.2 (no process substitution in
  # `source`), so learner shells use Homebrew's bash, found first on the shell's PATH.
  command -v brew >/dev/null || { echo "Homebrew is required on macOS for ttyd and bash" >&2; exit 1; }
  brew list ttyd >/dev/null 2>&1 || brew install ttyd
  brew list bash >/dev/null 2>&1 || brew install bash
  ln -sf "$(brew --prefix)/bin/ttyd" ttyd
  ln -sf "$(brew --prefix)/bin/bash" bash
  ;;
*) echo "unsupported OS $(uname -s)" >&2; exit 1 ;;
esac
echo "binaries in $(pwd):"; ls
