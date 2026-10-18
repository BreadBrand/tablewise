---
paths:
  - "frontend/src/**/*.module.css"
  - "frontend/src/index.css"
  - "frontend/src/components/**/*.tsx"
  - "frontend/src/pages/**/*.tsx"
---

- Colors come from the `--color-*` tokens in `index.css`. A new foreground and background pair gets a case in `lib/contrast.test.ts`.
- Design for the phone first; below 640 px nothing wraps unexpectedly or scrolls horizontally.
- Animate with `transform` and `opacity` only, never layout properties.
- A loader appears only after a 200 ms delay and keeps the header visible. Do not add a flat minimum display time.
- Overlays follow the existing pattern: a backdrop that closes them, Escape, locked page scrolling, a labelled dialog, and focus moved in and back out.
- A visual or behavior decision with a reason is recorded in `docs/decisions.md` under "UI and loading".
