# HX-019 — Positional reveal playground: ordered lights-up effect with d3/SVG room visualization

Type: feature
Severity: —
Status: in-progress
Date: 2026-12-06
Links: plans/06-positional-reveal-playground.md, HX-020
Plan: plans/06-positional-reveal-playground.md

## Goal

In-app playground for positional effects: a switch + options that reveal lights in positional order (big lamps → small lamps or reverse) with configurable delay, plus a light-position visualization showing what turns on 1st/last as settings change.

## Steps

1. (fill in)

## Verification evidence

- (fill in: commands run + outcome, labelled unit / e2e / vdev / browser / hardware)

## Outcome

- commit b9b652e
- go test ./internal/mux ./internal/server ok (reveal order/reverse/size/hold/z-axis, compile, mux API vs fakeBridge); Playwright e2e vs scripts/fakebridge: playground tab in shell nav, SVG room map with order badges, re-rank on axis/direction change (231->213 on reverse), Apply PUTs reveal lane, Start -> /api/mux/state.running=true, 52 PUT /clip/v2/resource/light/* on fake bridge; screenshot .vibe/shot-playground.png

## Corrections (user review, 2026-12-06)

v1 (commit b9b652e) was wrong in one important way: the Playground's "Apply"
injected a `reveal` lane into the **mux document**, whose default is the
temporary "Salon warm pulse" demo — so running the playground dragged the
demo effect along, and the walk fought the mux output instead of applying
the light setting itself. Also, brightness came from the effect pixel, i.e.
derived from the light's previous on state, so the brightness slider did not
really apply.

Corrected behavior (reimplemented in the follow-up commit):

- The walk is **server-side and hooks `room_toggle`** from the Lights tab:
  toggling a room walks the room's on/off setting over **all lights in the
  room** in positional order (HX-019 settings), one step of `step` lights
  every `stagger_ms`, applying the **configured brightness** (and optional
  color) to each light as it turns on — never the previous on value. Turning
  off walks the reverse order. `room_brightness` for a room with an active
  walk is swallowed so it cannot flatten the stagger. Single-light toggles
  are unchanged (no walk).
- Settings live server-side in `~/.config/huemux/reveal.json`
  (`config.RevealStore`, GET/PUT `/api/reveal`, POST `/api/reveal/walk` for
  preview), shared by the Playground and the Lights tab.
- The Playground no longer touches `/api/mux` at all; it only edits
  `/api/reveal` and previews via `/api/reveal/walk`. The `reveal` mux effect
  stays in the effect catalog as a regular effect, but the demo document is
  never modified by the playground.
- `lightctl.LightCommand` gained `HasColor` so a walk without a configured
  color does not turn lights on black.
