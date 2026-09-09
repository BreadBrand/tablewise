# Tablewise — Brand Guide

Captures the brand decisions made during planning, so they live alongside the spec/requirements/schema rather than only in conversation history.

## Color palette — earthy & rustic

| name | hex | usage |
|---|---|---|
| olive | #D9A441 | secondary accent |
| rust | #B5502D | primary accent (wordmark color on light backgrounds) |
| walnut | #4E3A2E | dark background variant (logo lockup, possibly headers/nav) |
| oat | #EDE3D0 | light background / off-white text on dark backgrounds |
| moss | #8A9B6E | checkmark accent — chosen over olive for better contrast against the dark walnut background |

**Accessibility note:** olive (#D9A441) and moss (#8A9B6E) are both too light to pass WCAG text-contrast on the light oat/off-white backgrounds used through the app — as low as 1.8:1 for olive text on oat, well under the 4.5:1 minimum for normal text. Both are implemented as two-tier tokens: the swatch value above for backgrounds/fills, plus a darker same-hue derived shade (`--color-olive-text` #815D1A, `--color-moss-text` #5D6A49) for anywhere the color needs to read as actual text or a small icon on a light background. Where olive or moss is used as a *background* with foreground content on top (badges, feature icons), the foreground uses walnut or white — whichever passes — rather than the family's own light text/light-icon shade.

## Typography

**Nunito** — used as the sole typeface across the entire site (logo, headings, body, UI). No secondary font.

| context | weight |
|---|---|
| Logo / wordmark | 800 (Extrabold) |
| Headings / section titles | 700 (Bold) |
| Body text, labels, buttons | 400–600 (Regular–Semibold) |

Rationale for a single family: reduces font-loading cost (relevant to the PWA/mobile-first goal and NFR1), and keeps the whole product feeling like one coherent surface rather than splitting "brand voice" from "app voice."

## Logo

- **Mark**: a combined table + checkmark icon — a table silhouette with a checkmark line cutting through it, reading as both "table" (the app's namesake) and "planned/done" (the core value prop: meals get checked off a plan).
- **Primary lockup**: rust wordmark + icon on a light (oat/cream) background.
- **Reversed lockup**: oat/cream wordmark + moss-green checkmark accent, on a walnut background. Used where a dark treatment suits the context better (e.g. splash screen, footer).
- Small-size legibility (favicon, app icon) should be checked once final assets exist — fine linework that reads well large can lose detail shrunk down; a simplified/bolder variant just for tiny sizes is a normal fallback if needed, not a compromise on the main mark.

## Interaction philosophy: playful, whimsical micro-animations

The site should feel playful and fun to use, not purely utilitarian — small delightful animations matter as much as the static visual identity. Reference points for the tone being aimed for:
- The animations on [[bread-machine-dev]]
- The logo hover animation on YNAB.com — a small, charming detail that rewards noticing rather than being purely decorative

This is a design *principle* to carry through development, not a spec for specific animations. Individual animations (hover states, transitions, small delighters) should be designed per-component as each part of the UI gets built, rather than fully pre-specified here — the goal is consistent tone (subtle, charming, rewarding) applied case-by-case as components are actually built, not a fixed animation library decided up front.
