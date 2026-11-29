---
version: 1
slug: "internal-web-templates-home-html"
primary_target: "internal/web/templates/home.html"
related_targets: ["internal/web/templates/layout.html","internal/web/static/app.css"]
---

# Surface: LabCluster landing (home) and the site shell

Mode: Persuade (home). Labs, lab, playground, leaderboard, profile, workspace, docs, contribute, about inherit the world in Operate/Read register; docs stay calm and professional.
Audience: Kubernetes learners and engineers moving into GPU and AI infrastructure, equally. Action: sign in with GitHub and start a lab.
Proof: live counts (learners, labs, tracks, contributors) and two "Community user" testimonials only. Nothing invented; the deployed site's "sessions run / private cluster per learner / $0" numbers are gone.
Constraints: Go templates, one stylesheet, small vanilla JS, no build step, strict CSP (no inline style or script); static parts paint on first response; prefers-reduced-motion respected; touch-first.

## Direction contract

THESIS: Every lab is a die on one silicon wafer, and one die has failed probe. The page refuses the dev-tool default of a centred headline over a terminal screenshot and a row of feature cards.

OWN-WORLD: Cleanroom dark (#0a0b10) under cool white light; a physical wafer with a spectral sheen (violet #8a7dff, teal #4fd1c5, silver #d9dde6) that moves with the light; dies in a strict grid. Amber #ffb547 means a failed die or fault and nothing else; teal means a passed check. Apple liquid glass cards (translucent, bright top edge, soft offset shadow, continuous corners, press scale .97). Hanken Grotesk for voice, JetBrains Mono only for die coordinates, kubectl and measurements. Colour lives in the silicon and the light; text stays achromatic.

STORY: The visitor watches a wafer get probed die by die, sees one die fail amber, reads that each lab is a real failure on a cluster of their own, believes it through live counts and community words, and signs in to fix that die.

FIRST VIEWPORT: Headline left, about 80px, "One die on the wafer is failing.", one sentence, primary action "Sign in with GitHub" / "Start a lab". Right: a wafer about 1100px across arcs in from the right edge, die grid catching a spectral sheen; the amber die sits upper-left of the wafer's visible face. A glass card bottom-left of the wafer names the lab (title, difficulty, minutes) and starts it.

FORM: Silicon Wafer, my grounded candidate 1 of 7 (IMPECCABLE'S PICK, chosen by the user over the assigned Fibre Light), seed:dd0f324eb8ae2b99. Raises carried: colour confined to light, text achromatic (iridescent cloud edge); attention is illumination (luminescent understory). Signature interaction: the wafer-probe sweep tests every die on load and stops on the amber die; tapping a lab die moves the glass card to it; the sheen follows the pointer and scroll. Motion grammar: probe sweep, exponential ease-out from a visible default, one authored moment, quiet elsewhere.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
