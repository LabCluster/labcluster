# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Two audiences, served equally:

- People new to Kubernetes who want hands-on practice from the basics.
- Platform, SRE and DevOps engineers who know some Kubernetes and are now being handed GPU and inference workloads.

Both arrive wanting to practise on a real cluster rather than watch videos, usually in short focused sessions (15 to 40 minutes) in a desktop browser.

## Product Purpose

LabCluster is a free, open-source lab platform for Kubernetes and GPU infrastructure. Every lab gives the learner a cluster of their own with something broken in it (a GPU pod that will not schedule, a crash loop, a quota that deadlocks a rollout). The learner fixes it with kubectl in a browser terminal, is graded on the spot by visible and hidden checks, and climbs a leaderboard. There is also a playground cluster with A100, L4 and CPU nodes.

Success: a learner starts a lab within seconds of arriving, fixes it, and comes back for the next one; engineers contribute their own labs.

## Positioning

A private Kubernetes control plane per learner, started in seconds, graded automatically against the goal and against the rules the goal forbids breaking, free with no paid tier, and community-built: a lab is YAML and shell in a public repository, credited to its author.

## Operating Context

- Learners sign in with GitHub, pick a lab from three tracks (Foundations, Kubernetes internals, GPU scheduling), work in the browser terminal, press Grade, and finish.
- Contributors write labs in the GitHub repository (github.com/LabCluster/labcluster), test them with `make lab-test`, and open pull requests; GitHub Codespaces is supported.
- Hosted at labcluster.dev behind Cloudflare.

## Capabilities and Constraints

- Server-rendered Go templates, one stylesheet, a little vanilla JavaScript, no frontend build step. Pages must stay fast: static parts render on the first response.
- Session clusters run a real API server, scheduler and controllers; nodes and container processes are simulated (KWOK). Learner-facing pages do not label simulation; the docs explain it where contributors need it.
- Leaderboard (all time and last 30 days), public profiles with a privacy toggle, Docs, Contribute, Resources and About pages.
- Concurrency is capped (currently 4 sessions platform-wide, 3 per learner per day).

## Brand Commitments

- Name: LabCluster. The mark is open to redesign; the earlier flask-and-cloud image is reference only.
- Creator and maintainer: Prianshu Mukherjee (About page shows "Creator, Maintainer" under the name; no companies named).
- Licences: platform Apache-2.0, labs CC BY 4.0.

## Evidence on Hand

- Live counts the site may show: registered users (learners), number of labs, learning tracks, and contributors (lab authors from `lab.yaml` plus GitHub repository contributors).
- Two testimonials, attributed only as "Community user":
  - "Learn Kubernetes by doing, not just watching. Having my own cluster makes every lesson hands-on."
  - "Real-world challenges, hands-on debugging and instant evaluation. Learning infrastructure has never felt this practical."
- Headshot: `internal/web/static/prianshu.webp`.
- Absent, never fabricate: company logos, partners, press, ratings, session-time or cost claims beyond what the platform measures.

## Product Principles

1. Hands-on first: the cluster and the terminal are the product, so they lead every surface.
2. Honest proof: only real, measured numbers and the testimonials above.
3. Open by default: contributing a lab is easy and visibly credited.
4. Fast: no surface may make a learner wait for decoration.

## Accessibility & Inclusion

WCAG 2.1 AA contrast and keyboard access; motion respects `prefers-reduced-motion`.
