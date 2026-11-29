# Learner terminal: ttyd + kubectl, helm, k9s, vim, jq. Runs as uid 1000 with a
# read-only root filesystem; HOME and /tmp are emptyDirs (see session.TerminalObjects).
FROM debian:bookworm-slim
ARG TARGETARCH=amd64
ARG TTYD_VERSION=1.7.7
ARG KUBECTL_VERSION=v1.34.2
ARG HELM_VERSION=v3.19.0
ARG K9S_VERSION=v0.50.16
RUN case "$TARGETARCH" in amd64) TTYD_ARCH=x86_64 ;; arm64) TTYD_ARCH=aarch64 ;; *) echo "unsupported $TARGETARCH" >&2; exit 1 ;; esac \
 && apt-get update && apt-get install -y --no-install-recommends \
      bash bash-completion ca-certificates curl jq vim-tiny less procps \
 && curl -fsSLo /usr/local/bin/ttyd https://github.com/tsl0922/ttyd/releases/download/${TTYD_VERSION}/ttyd.${TTYD_ARCH} \
 && curl -fsSLo /usr/local/bin/kubectl https://dl.k8s.io/release/${KUBECTL_VERSION}/bin/linux/${TARGETARCH}/kubectl \
 && curl -fsSL https://get.helm.sh/helm-${HELM_VERSION}-linux-${TARGETARCH}.tar.gz | tar xz -C /tmp && mv /tmp/linux-${TARGETARCH}/helm /usr/local/bin/ \
 && curl -fsSL https://github.com/derailed/k9s/releases/download/${K9S_VERSION}/k9s_Linux_${TARGETARCH}.tar.gz | tar xz -C /usr/local/bin k9s \
 && chmod +x /usr/local/bin/* \
 && apt-get purge -y curl && apt-get autoremove -y && rm -rf /var/lib/apt/lists/* /tmp/* \
 && useradd -u 1000 -m -d /home/learner -s /bin/bash learner
COPY bashrc /etc/labcluster/bashrc
USER 1000
WORKDIR /home/learner
EXPOSE 7681
ENTRYPOINT ["ttyd"]
