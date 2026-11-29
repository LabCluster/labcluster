# Contributing to LabCluster

Thank you for helping. The most valuable contribution is a lab: a realistic failure you have
debugged, packaged so others can practise it. You do not need to know Go.

- **Write a lab**: [docs/writing-labs.md](docs/writing-labs.md)
- **Set up, codebase and pull requests**: [docs/contributing.md](docs/contributing.md)
- **Propose a lab or report a bug**: open an issue from the templates
- **Report a vulnerability**: privately, from the repository's Security tab ([SECURITY.md](SECURITY.md))

Quick start for a lab:

```sh
make bins && make new-lab ID=<id> TRACK=<track>
make validate && make lab-test LAB=<id>
```

By contributing you agree to follow the [code of conduct](CODE_OF_CONDUCT.md), and that platform
code you contribute is licensed under Apache-2.0 and lab content under CC BY 4.0.
