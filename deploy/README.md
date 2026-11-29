# Deploying LabCluster

- `base/`: everything that runs in the `labcluster-system` namespace: the LabSession CRD, RBAC,
  the website, the session controller, Cloudflare Tunnel and network policies.
- `overlays/production/`: your settings (`config.env`) and the image versions the deploy
  workflow pins (`release.env`, `kustomization.yaml`).

The full guide, including the one-time setup, is [docs/self-hosting.md](../docs/self-hosting.md).
