# LabCluster

Free, hands-on labs for Kubernetes and GPU infrastructure. Every lab gives you a cluster of your
own with something broken in it: a GPU pod that will not schedule, a crash loop, a quota that
deadlocks a rollout. Fix it with kubectl in the browser, get graded on the spot, and climb the
leaderboard.

- **Learn**: break/fix scenarios across Foundations, Kubernetes internals and GPU scheduling, plus a
  playground cluster with A100, L4 and CPU nodes.
- **Free and open**: no paid tier. The platform is Apache-2.0 and the labs are CC BY 4.0.
- **Community-built**: a lab is YAML and shell in this repository. Write one, test it with one
  command, and your name goes on it.

## Write a lab in five minutes

```sh
make bins                                          # pinned Kubernetes, KWOK and ttyd binaries (Linux x86-64 or arm64, or macOS)
make new-lab ID=my-first-lab TRACK=0-foundations   # copy the template
make validate                                      # check it
make lab-test LAB=my-first-lab                     # a real cluster: starts broken, your fix scores 100
```

Or open the repository in GitHub Codespaces, where everything is installed for you. The full
guide is [docs/writing-labs.md](docs/writing-labs.md).

## Run it locally

```sh
make dev        # Postgres in Docker, a local host cluster, the site on http://127.0.0.1:8080
```

Sign in with the development form (any username), open a lab and press **Start session**.
Development mode is for your own machine only; see [docs/security.md](docs/security.md).

## Documentation

| | |
| --- | --- |
| [Getting started](docs/getting-started.md) | Sessions, grading, the leaderboard and the playground |
| [Writing labs](docs/writing-labs.md) | The lab authoring guide and `lab.yaml` reference |
| [Contributing](docs/contributing.md) | Development setup, code layout and pull requests |
| [How it works](docs/how-it-works.md) | Architecture, session lifecycle and design decisions |
| [Self-hosting](docs/self-hosting.md) | Deploying to Kubernetes with CI/CD |
| [Security](docs/security.md) | Isolation model and reporting vulnerabilities |

The same pages are served on the website at `/docs`.

## Repository layout

```
cmd/labcluster/    the single binary: web, controller, session-host, dev, lab tooling
internal/          website, store, controller, session clusters, grader, lab schema
labs/              the labs (labs/_template is the starting point)
docs/              documentation, also served at /docs
deploy/            Kustomize manifests for production
images/terminal/   the learner terminal image
.github/           CI, release and deploy workflows, issue and PR templates
```

## Licence

Platform code: [Apache-2.0](LICENSE). Lab content under `labs/`: [CC BY 4.0](labs/LICENSE).
`internal/simruntime/stages.yaml` includes KWOK's stages (Apache-2.0).

Created and maintained by Prianshu Mukherjee.
