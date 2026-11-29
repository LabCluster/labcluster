# Getting started

LabCluster gives you a Kubernetes cluster of your own for each lab, a terminal in the browser, and a grader that tells you when the job is done. This page covers everything you need for your first session.

## Sign in

Sign in with GitHub from any page. LabCluster reads your public profile (username, name and avatar) and your email verification status; it never asks for access to your repositories.

To keep the platform free, new GitHub accounts need a verified email and at least one public repository, or need to be at least 30 days old.

## Pick a lab

The [catalogue](/labs) is organised into tracks. Each lab card shows:

- **Difficulty**: beginner, intermediate or advanced. This also sets how many points the lab is worth.
- **Format**: *Break/fix* labs start with something broken for you to diagnose and repair. *Guided* labs walk you through a skill.
- **Time**: the typical time to finish. Each session also has a hard time limit, shown on the lab page.

The lab page states the **goal** and the **rules**: what "fixed" means, and what you must not change to get there (for example, "do not change node capacity"). Read both before you start.

## Work in your session

Press **Start session**. Your cluster is created in a few seconds, and the workspace opens with the lab on the left and a terminal on the right. `kubectl` is ready and already pointed at your cluster; `k` is an alias for it.

Good to know:

- The cluster is yours alone and is deleted when the session ends. Only your score is kept.
- Nodes, pods, events, quotas, the scheduler and the controllers behave as they do in any Kubernetes cluster. `kubectl logs` shows the output each lab provides. `kubectl exec`, `port-forward` and `logs --previous` are not available, because no container processes run in lab clusters.
- **Hints** are revealed one at a time, from "where to look" to "what to change". Using them does not cost points.

## Grade your work

Press **Grade** whenever you like. The grader runs every check against your cluster and shows which pass. **Hidden checks** appear only after you grade: they make sure the fix keeps to the rules in the goal, so a shortcut such as deleting the broken Deployment does not score.

Grade as often as you want. Your best grade counts. When you are done, press **Finish**; the session is graded one last time and the cluster is deleted. If the time limit passes, you get a short grace period, then the session is graded and closed for you.

## Limits

LabCluster is free because usage is capped:

- one session at a time;
- three sessions in any 24 hours (sessions that fail to start do not count);
- a platform-wide cap on concurrent sessions. If it is reached, try again in a few minutes.

## The leaderboard and your profile

Every lab is worth points: **100** for beginner, **200** for intermediate and **300** for advanced, multiplied by your best score as a share of the maximum. A lab you have solved at 100% counts as *solved*. Retrying can only raise your score.

Your profile at `/u/<your-github-username>` lists the labs you have solved and your rank. It is public by default so you can link to it; you can make it private from the profile page, which also removes you from the [leaderboard](/leaderboard).

## The playground

The [playground](/playground) gives you a cluster with GPU and CPU nodes and no goal. Use it to try a scheduling idea, rehearse commands, or break things on purpose. Playground sessions count towards your daily limit and do not earn points.
