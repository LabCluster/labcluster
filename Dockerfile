# syntax=docker/dockerfile:1
# LabCluster platform image: one binary that is the website, the session controller and
# each session's control-plane host, plus the labs and the pinned Kubernetes binaries a
# session control plane runs. Built and pushed by .github/workflows/release.yaml.

FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/labcluster ./cmd/labcluster \
 && /out/labcluster lab validate labs

FROM debian:bookworm-slim AS bins
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/*
COPY hack/fetch-bins.sh /fetch-bins.sh
RUN /fetch-bins.sh /bins && rm /bins/ttyd

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/* \
 && useradd -u 10001 -m labcluster
COPY --from=bins /bins/ /usr/local/lib/labcluster/bin/
RUN ln -s /usr/local/lib/labcluster/bin/kubectl /usr/local/bin/kubectl
COPY --from=build /out/labcluster /usr/local/bin/labcluster
COPY labs /labs
ENV LABCLUSTER_LABS=/labs LABCLUSTER_BIN_DIR=/usr/local/lib/labcluster/bin
USER 10001
ENTRYPOINT ["labcluster"]
