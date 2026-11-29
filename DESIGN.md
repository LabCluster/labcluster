---
name: LabCluster
description: Free, open-source Kubernetes and GPU labs; every lab is a broken cluster of your own, graded on the spot.
colors:
  cleanroom: "#0a0b10"
  cleanroom-surface: "#101219"
  cleanroom-surface-2: "#171a23"
  cleanroom-border: "rgba(222,228,240,.1)"
  cleanroom-border-2: "rgba(222,228,240,.2)"
  cleanroom-ink: "#f2f4f8"
  cleanroom-ink-2: "#c2c8d4"
  cleanroom-muted: "#8d94a3"
  sheen-violet: "#8a7dff"
  sheen-teal: "#4fd1c5"
  sheen-silver: "#d9dde6"
  fault-amber: "#ffb547"
  app-bg: "#ffffff"
  app-surface: "#f8fafc"
  app-surface-2: "#f1f5f9"
  app-border: "#e2e8f0"
  app-border-2: "#cbd5e1"
  app-ink: "#0f172a"
  app-ink-2: "#334155"
  app-muted: "#64748b"
  app-accent: "#4f46e5"
  app-accent-2: "#4338ca"
  app-accent-soft: "#eef2ff"
  app-ok: "#059669"
  app-warn: "#b45309"
  app-err: "#dc2626"
  terminal: "#0b1020"
  terminal-ink: "#d6deeb"
  flow-ground: "#0b0e12"
typography:
  display:
    fontFamily: "Hanken Grotesk, ui-sans-serif, system-ui, -apple-system, Segoe UI, sans-serif"
    fontSize: "clamp(44px, 6vw, 84px)"
    fontWeight: 600
    lineHeight: 1
    letterSpacing: "-0.045em"
    fontFeature: "ss01"
  headline:
    fontFamily: "Hanken Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "clamp(30px, 3.6vw, 48px)"
    fontWeight: 600
    lineHeight: 1.06
    letterSpacing: "-0.035em"
  title:
    fontFamily: "Hanken Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "20px"
    fontWeight: 600
    letterSpacing: "-0.02em"
  lede:
    fontFamily: "Hanken Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "20px"
    fontWeight: 400
    lineHeight: 1.55
  body:
    fontFamily: "Hanken Grotesk, ui-sans-serif, system-ui, sans-serif"
    fontSize: "17px"
    fontWeight: 400
    lineHeight: 1.6
  label-mono:
    fontFamily: "JetBrains Mono, ui-monospace, SFMono-Regular, Menlo, monospace"
    fontSize: "12.5px"
    fontWeight: 400
    letterSpacing: "0.02em"
  app-display:
    fontFamily: "ui-sans-serif, system-ui, -apple-system, Segoe UI, Roboto, Helvetica Neue, Arial, sans-serif"
    fontSize: "clamp(30px, 4vw, 44px)"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.015em"
  app-body:
    fontFamily: "ui-sans-serif, system-ui, -apple-system, Segoe UI, Roboto, Helvetica Neue, Arial, sans-serif"
    fontSize: "16px"
    fontWeight: 400
    lineHeight: 1.6
  app-mono:
    fontFamily: "ui-monospace, SFMono-Regular, SF Mono, Menlo, Consolas, Liberation Mono, monospace"
    fontSize: "13.5px"
    lineHeight: 1.6
rounded:
  pill: "99px"
  glass: "22px"
  band: "28px"
  statusline: "16px"
  die: "9px"
  app-card: "12px"
  app-button: "10px"
  app-control: "8px"
spacing:
  gutter: "24px"
  grid-gap: "20px"
  glass-pad: "28px"
  section: "104px"
  section-narrow: "72px"
  app-card-pad: "22px"
  app-grid-gap: "18px"
  app-section: "64px"
components:
  button-primary:
    backgroundColor: "#ffffff"
    textColor: "{colors.cleanroom}"
    rounded: "{rounded.pill}"
    padding: "11px 22px"
    height: "44px"
  button-primary-lg:
    backgroundColor: "#ffffff"
    textColor: "{colors.cleanroom}"
    rounded: "{rounded.pill}"
    padding: "14px 28px"
    height: "52px"
  button-secondary:
    backgroundColor: "rgba(255,255,255,.06)"
    textColor: "{colors.cleanroom-ink}"
    rounded: "{rounded.pill}"
    padding: "11px 22px"
    height: "44px"
  glass-card:
    backgroundColor: "rgba(255,255,255,.05)"
    textColor: "{colors.cleanroom-ink}"
    rounded: "{rounded.glass}"
    padding: "{spacing.glass-pad}"
  die-card:
    backgroundColor: "rgba(255,255,255,.05)"
    textColor: "{colors.cleanroom-ink}"
    rounded: "{rounded.glass}"
    padding: "22px 24px"
    width: "340px"
  chip-fault:
    backgroundColor: "rgba(255,181,71,.12)"
    textColor: "{colors.fault-amber}"
    rounded: "{rounded.pill}"
    padding: "2px 10px"
  chip-pass:
    backgroundColor: "rgba(79,209,197,.12)"
    textColor: "{colors.sheen-teal}"
    rounded: "{rounded.pill}"
    padding: "2px 10px"
  app-button-primary:
    backgroundColor: "{colors.app-accent}"
    textColor: "{colors.app-bg}"
    rounded: "{rounded.app-button}"
    padding: "10px 18px"
  app-button-primary-hover:
    backgroundColor: "{colors.app-accent-2}"
  app-button-secondary:
    backgroundColor: "{colors.app-bg}"
    textColor: "{colors.app-ink}"
    rounded: "{rounded.app-button}"
    padding: "10px 18px"
  app-card:
    backgroundColor: "{colors.app-bg}"
    textColor: "{colors.app-ink}"
    rounded: "{rounded.app-card}"
    padding: "{spacing.app-card-pad}"
  app-chip:
    backgroundColor: "{colors.app-surface-2}"
    textColor: "{colors.app-ink-2}"
    rounded: "{rounded.pill}"
    padding: "2px 10px"
---

# Design System: LabCluster

## Overview

**Creative North Star: "The Silicon Wafer"**

Every lab is a die on one silicon wafer, and one die has failed probe. The static pages (home, about, contribute, 404) are a cleanroom: near-black space under cool white light, where colour lives only in the silicon and in the light catching it, and the text stays achromatic. A physical wafer with a thin-film spectral sheen (violet, teal, silver) turns with the pointer and the scroll; its dies sit in a strict grid. Over it float pieces of Apple-style liquid glass, and controls are soft pills that give way under the finger.

LabCluster has two registers and both are binding. The **Silicon Wafer** register is scoped entirely under `body.lux` and covers the persuasive and personal pages. The **App** register is the deployed light system on `:root`: white ground, slate ink, indigo accent, system fonts, 12px cards. It runs the working surfaces (labs, lab, workspace, playground, leaderboard, profile) and the docs, and it stays as shipped; new work on those pages extends it rather than importing the wafer.

Motion is one authored moment and quiet elsewhere: the probe sweep on load, then only small, interruptible feedback. Content is visible by default; nothing waits on decoration.

**Key Characteristics:**
- Cleanroom dark ground (#0a0b10) with achromatic ink; colour confined to the wafer sheen and to state.
- Amber is a fault, teal is a pass. Nothing else uses them for meaning.
- One glass material, used only where something floats over the wafer or its light (the header bar and the die card); below the hero, cards are flat #11131b panels with a hairline.
- Pill controls, 44px minimum, 0.97 press scale.
- Hanken Grotesk for voice; JetBrains Mono only for measurements, die coordinates, counts and code.
- App pages keep the deployed light system unchanged.

## Colors

The wafer register is a near-black monochrome lit by a three-colour thin-film sheen; the app register is a cool white-and-slate system with a single indigo accent.

### Primary
- **Cleanroom Ink** (cleanroom-ink): headlines, body emphasis, links and the selected nav pill on wafer pages. On these pages the accent token is deliberately mapped to ink, so links and focus read as light, not hue.
- **Indigo Accent** (app-accent, hover app-accent-2): the App register's one accent: primary buttons, links, current nav underline, track labels, focus outline.

### Secondary
- **Spectral Violet** (sheen-violet): thin-film sheen on the wafer, text selection (40% alpha), the violet end of the contribute band gradient, and the track colour for GPU, serving and distributed tracks.
- **Spectral Teal** (sheen-teal): sheen, and the meaning "passed": pass chips, the pass mini-die, and tick marks. Never a track colour.
- **Spectral Silver** (sheen-silver): sheen highlight, the wafer rim, the focus ring on wafer pages, and the track colour for every other track.

### Tertiary
- **Fault Amber** (fault-amber): a failed die or a fault. The one selected lab die on the wafer, the die coordinate on the die card, the fail mini-die, the warn chip.

### Neutral
- **Cleanroom** (cleanroom): page ground; the hero adds a radial lift to #161a26 behind the wafer.
- **Cleanroom Surface / Surface 2** (cleanroom-surface, cleanroom-surface-2): inline code, inputs, opaque mobile menu.
- **Cleanroom Hairlines** (cleanroom-border, cleanroom-border-2): section rules, statusline frame, underline colour of links.
- **Cleanroom Ink 2** (cleanroom-ink-2): body copy, ledes, card text.
- **Cleanroom Muted** (cleanroom-muted): fine print, captions, meta lines.
- **App neutrals** (app-bg, app-surface, app-surface-2, app-border, app-border-2, app-ink, app-ink-2, app-muted): slate ramp for the working pages; state colours app-ok, app-warn, app-err with their soft tints.
- **Terminal** (terminal, terminal-ink): the in-browser terminal and code blocks on app and docs pages.
- **Flow Ground** (flow-ground): the dark plate behind animated docs diagrams.

### Named Rules
**The Amber Means Failure Rule.** Fault Amber marks a failed die or a fault and nothing else. Teal marks a pass. Neither is used for decoration, emphasis or category.

**The Achromatic Text Rule.** On wafer pages, text is ink, ink-2 or muted. Colour lives in the silicon and the light, never in a headline or a link.

**The Two Registers Rule.** `body.lux` tokens never leak into app pages, and app tokens never style a wafer page. A page belongs to exactly one register.

## Typography

**Display / Body Font:** Hanken Grotesk (self-hosted, variable 300 to 700, stylistic set ss01 on), falling back to ui-sans-serif and system-ui.
**Mono Font:** JetBrains Mono (self-hosted, 400 to 600).
**App Font:** the system UI stack, with the system monospace stack for code and timers.

**Character:** a clean, slightly technical grotesk set tight and large for the voice; a precise mono that only ever carries numbers you could measure.

### Hierarchy
- **Display** (600, clamp 44 to 84px, line-height 1, tracking -0.045em): the one hero headline per page, capped at about 11ch on home; page heads use clamp 38 to 60px at 18ch.
- **Headline** (600, clamp 30 to 48px, line-height 1.06, tracking -0.035em): section heads, capped at 22ch, balanced wrapping.
- **Title** (600, 20px, tracking -0.02em): card and step titles; lab cards 21px; die-card lab name 20px at line-height 1.25.
- **Lede** (400, 20px, line-height 1.55, max 30ch; 18px on phones): the sentence under the hero headline. Smaller lede 18px at 56ch.
- **Body** (400, 17px, line-height 1.6): running text in ink-2. Quotes 21px at 1.45.
- **Label Mono** (400, 12.5px, tracking 0.02em): die coordinates. Counts in the statusline and leaderboard use mono with tabular numerals at 17px weight 500.
- **App** (system stack): h1 clamp 30 to 44px, h2 26px, h3 18px, body 16px at 1.6; table heads and h4/h5 are 12 to 13px uppercase at 0.06em.

### Named Rules
**The Mono Is A Measurement Rule.** JetBrains Mono appears only for die coordinates, counts, ranks, points, timers, kubectl and code. Never for headings, buttons or labels in prose.

## Layout

A 1200px container with a 24px side gutter in both registers.

Wafer pages: sections breathe at 104px vertical (72px at 1000px and below). Card grids use a 20px gap: steps and quotes in three and two columns, tracks in four, collapsing to two at 1000px and one at 640px. The home hero fills the viewport (up to 940px tall on desktop, full small-viewport height on narrow screens). On desktop the headline sits left and the wafer arcs in from the right edge, centred at about 90% of the width with a radius of about 64% of the hero height; the die card floats bottom-right at 7% / 12%. At 1000px and below the wafer moves to the top, a gradient fades it into the ground, the copy anchors to the bottom and the die card drops into flow under it.

App pages: 64px sections, 18px grid gaps, sidebars at 220 to 420px (catalogue 260px, lab rail 360px, workspace 420px, docs 220/200px) that stack and lose stickiness at 1000px. The workspace is a full-height split of brief and terminal.

## Elevation & Depth

The wafer register is layered glass over a lit dark ground. Depth comes from translucency and blur, a bright one-pixel top edge, and long soft drops that fall well below the element; the hero itself is lit from behind the wafer with a radial gradient. The app register is nearly flat: hairline borders with a faint two-step ambient shadow.

### Shadow Vocabulary
- **Glass edge and drop** (`box-shadow: 0 1px 0 rgba(255,255,255,.18) inset, 0 -1px 0 rgba(255,255,255,.03) inset, 0 30px 60px -30px rgba(0,0,0,.9)`): every glass card and the die card.
- **Primary pill glow** (`box-shadow: 0 1px 0 rgba(255,255,255,.8) inset, 0 12px 28px -12px rgba(217,221,230,.55)`): the white primary button; deepens to `0 16px 36px -12px rgba(217,221,230,.75)` on hover.
- **Fault / pass glow** (`0 6px 24px -6px rgba(255,181,71,.7)` / `rgba(79,209,197,.6)`): mini-dies only, so a state glows, a surface does not.
- **App ambient** (`box-shadow: 0 1px 2px rgba(15,23,42,.05), 0 4px 16px rgba(15,23,42,.05)`): app cards; the landing terminal mock uses `0 20px 50px rgba(15,23,42,.25)`.

### Named Rules
**The One Glass Rule.** Glass is for things floating over the wafer or its light: the header bar and the die card (a darker smoked glass, 28px blur, so its text reads over the sheen). Everything below the hero sits on flat #11131b panels with a hairline; glass over a flat field is decoration and is not allowed.

**The Light Is The Glow Rule.** Only the wafer's lab dies, the mini-dies and the primary pill emit light. Cards cast, they do not glow.

## Shapes

Continuous, generous corners on the wafer pages: 22px glass cards, 28px for the contribute band, 16px for the statusline frame, 24px for the headshot, and full pills (99px) for every button, nav item, chip, input and menu toggle. Dies are crisp squares with small radii (9px for mini-dies, about 5% of pitch on the wafer). The wafer is a true circle with an orientation notch at the bottom and a silver bevel stroke.

The app register uses tighter radii: 12px cards, 10px buttons, 8px nav items and inputs, pill chips and tabs.

## Components

### Buttons
Soft pills that respond the instant they are touched.
- **Shape:** full pill (99px), minimum 44px tall, 11px 22px padding; large 52px at 14px 28px.
- **Primary:** a white-to-silver vertical gradient (#fff to #e4e7ee) with cleanroom text and the primary pill glow; brightens to pure white on hover (fine pointers only).
- **Secondary:** 6% white glass with a 20% hairline and 16px blur, ink text; 11% white on hover.
- **Press:** scale 0.97 with an 80ms transition; otherwise transform 160ms on the house ease `cubic-bezier(.23,1,.32,1)`.
- **App register:** 10px radius, 600 weight 15px; indigo primary darkening to #4338ca on hover, bordered secondary, slate "dark" variant. No press scale.

### Chips
- **Wafer:** 7% white pill with a hairline; difficulty chips stay achromatic. Only the warn chip (amber on 12% amber) and done chip (teal on 12% teal) carry colour.
- **App:** slate pill at 12.5px; difficulty chips use green, blue and purple tints; warn and done chips.

### Cards / Containers
- **Corner Style:** 22px (wafer), 12px (app).
- **Background:** the glass material (wafer); white with a hairline (app).
- **Shadow Strategy:** glass edge and drop; app ambient. See Elevation.
- **Internal Padding:** 28px (wafer), 22px (app).
- **Linked cards:** lift 3px and brighten their border to 22% white on hover (fine pointers), press to 0.985.

### Inputs / Fields
- **Wafer:** the dev sign-in field is a surface-2 pill with a 20% hairline.
- **App:** 8px radius, slate border, 14px text.

### Navigation
- **Wafer:** a glass bar (cleanroom at 60%, 20px blur, 170% saturation) with a hairline below. Nav items are 36px pills in ink-2; hover fills 8% white; the current page sits in a 10% white pill. On phones the menu opens as an opaque blurred panel.
- **App:** a 92% white sticky bar with blur; nav items 15px weight 500 with a 2px indigo underline on the current page.

### The Wafer (signature)
A full-bleed canvas behind the hero copy. A wafer of polished silicon carries full-strength thin-film iridescence (violet, teal, silver bands at 92% from a conic gradient centred far off the disc, so no singularity shows), a specular falloff, dark scribe lines between whole dies, a raking rim lit brightest on the light side, and an orientation notch. On load a probe needle steps the dies in serpentine rows over about 2.2s with an ease-out; untested dies sit darkened until it passes. Only the selected lab die is amber, breathing on a 650ms sine for up to 12s; other lab dies wait in a silver outline and turn amber when selected. Tapping a lab die moves the die card under it. The sheen eases (factor 0.12 per frame) toward the pointer and scroll position. The loop stops when nothing is changing or the hero is off screen. Under reduced motion it is drawn once, fully tested.

### Die Card (signature)
A 340px smoked-glass card anchored under the selected die (it glides there over 700ms on the iOS drawer curve when another lab die is tapped) that names the lab: the title at 20px, then a meta line holding the mono amber die coordinate ("die 12 · failed probe"), difficulty and minutes, and a "Start" link whose arrow slides 4px on hover. Swapping labs plays a 320ms rise of 6px with fade.

### Mini-die and Statusline
- **Mini-die:** a 44px square at 9px radius with a silicon gradient and an inset frame; fail (amber) and pass (teal) variants glow. Used as the step marker.
- **Statusline:** a single hairline-framed 16px-radius row of live counts, mono numerals in ink over ink-2 labels.

### Track Art
120 by 90 line illustrations drawn in Go (`trackart.go`) with presentation attributes only, so the CSP holds. Lines take the card's muted ink (ink on hover); the part that matters (class `a` / `a-stroke`) takes the track colour.

### Reveal
Below-the-fold `[data-reveal]` items only (step cards, quotes, track cards) start at opacity 0.35 and 16px down, then rise once on intersection: opacity 500ms, transform 600ms on the house ease, siblings staggered 60ms up to 240ms. Items already in view never animate. Reduced motion skips it.

### Docs Flow Figures (App register)
Animated SVG diagrams in a `.flow` figure: a 12px-radius flow-ground plate with 16px padding. Connectors are dashed strokes that run on a 1.4s linear loop and stop under reduced motion.

## Do's and Don'ts

### Do:
- **Do** put every wafer-page rule under `body.lux`, and leave the `:root` app system as shipped.
- **Do** keep text achromatic on wafer pages: ink (#f2f4f8), ink-2 (#c2c8d4), muted (#8d94a3).
- **Do** use the one glass material for cards over the cleanroom, at 22px radius and 28px padding.
- **Do** make every control a pill at least 44px tall with a 0.97 press.
- **Do** set measurements, coordinates, counts and code in JetBrains Mono with tabular numerals, and everything else in Hanken Grotesk.
- **Do** keep content visible by default; arm entrances only for `[data-reveal]` items below the fold, and draw the wafer once under reduced motion.
- **Do** keep illustrations as inline SVG with presentation attributes, coloured through the track colour.

### Don't:
- **Don't** use Fault Amber for anything but a failure or fault, or teal for anything but a pass.
- **Don't** colour headlines, links or body text with the sheen colours.
- **Don't** bring wafer glass, pills or dark tokens into labs, lab, workspace, playground, leaderboard, profile or docs.
- **Don't** add inline styles or scripts; the CSP forbids them.
- **Don't** animate content into existence above the fold or make the learner wait on decoration.
- **Don't** add a second hero moment; the probe sweep is the page's one authored motion.
