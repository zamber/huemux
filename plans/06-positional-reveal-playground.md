# 06 — Positional reveal playground

Status: proposed (ticket HX-019). Builds on the entertainment-area positions
already read by `internal/hue` (`Position{X,Y,Z}` per channel,
`clip.go:267-286`) and already plumbed into presets (`Engine.MusicLayout`,
`engine.go:480`).

## Goal

An in-app **Playground** page where a "lights up" reveal is configured and
previewed against a virtual room: lights come on one after another in
positional order (big lamps → small lamps, or the reverse) with a configurable
delay, instead of the whole room flashing at once. The page shows a top-down
room map with every light placed at its real position, numbered in the order
they will turn on, and re-numbers live as the settings change.

## Data: real positions into the mux

Today `resolveMuxLights` (server/mux_api.go:101-127) assigns a **synthetic
circle** because "the entertainment-area positions [are not] wired in". Fix
that first — it is the shared substrate for both this plan and the mux lamp
stage:

- `mux.Light` gains `Z float64` and `Size float64` (+`HasPos bool`). Positions
  from the selected area's channels (`Engine.MusicLayout()` positions map,
  keyed by light RID) are normalized −1..+1 → 0..1. `Size` is derived from the
  light's CLIP archetype (pendant/flexible/chandelier = 1.0 "big lamp",
  play/lightstrip = 0.45, candle = 0.2 "small"), so "big → small" ordering works
  without any new bridge data. When no area is selected (lights-only profile),
  keep the circle fallback with `HasPos=false`.
- `attachMux` re-runs when an area is selected (`select_area` handler) so the
  inventory picks up real positions without a restart.

## The `reveal` effect (mux core)

New effect in `internal/mux/effects.go`, registered like the others — the lane
mixer UI picks it up from `Catalog()` with **zero frontend changes**:

- params: `color`, `brightness`, `axis` (x | y | z | index | size),
  `direction` (forward | reverse), `speed` (sweeps/s, sets the delay between
  lights), `width` (fraction of the sweep the ramp covers — small = strict
  stagger), `trail` (decay behind the head), `hold` (0..1 steady level a light
  keeps after the sweep has passed it, until the cycle restarts), `source`
  (phase offset, e.g. beat).
- math: per light, `t = axisValue(axis, light)` in 0..1; sweep head
  `h = frac(now*speed + source)`; wrapped distance `d = min(|h-t|, 1-|h-t|)`;
  `intensity = smoothstep(clamp01(1 - d/(width/2)))` plus `hold` once passed.
  `axisValue` gains `z` and `size` cases.
- A matching `reveal` output primitive can later land in `internal/preset`
  (where `Pos3`/`distance3` already exist) for the music path — out of scope
  here; the mux path reaches real lights over REST today, no DTLS needed.

## Playground page

- New tab `web/playground.html|js|css`, wired exactly like mux: `addFrame` in
  `app.html`, tab entry in `shared/shell.js` (`frames`, `NAV_KEY`, `PATH`,
  `tabFromLocation`), nav link in `shared/header.js` gated on `f.mux`,
  `nav.playground` + `playground.*` keys in `web/shared/i18n/en.json`
  (other locales fall back to English).
- Room map: inline `<svg>` (no new vendor lib — the repo deliberately avoids
  them; d3 was considered and rejected for a 20-circle diagram), x/y projected
  top-down, radius scaled by `size`, z shown as a ring. Each light gets an
  order badge computed **client-side with the same axis/direction math** as
  the effect, so dragging a slider instantly shows what turns on 1st…last.
- Controls: enable switch (adds/removes the reveal lane in the mux document),
  axis, direction, speed (delay), width, trail, hold, color, brightness;
  **Apply** (`PUT /api/mux` with the lane), **Start/Stop** (`/api/mux/start|stop`),
  live fill from `/api/mux/state` polling (same 200 ms pattern as mux.js).
- Preview-only when unpaired or no positions (`HasPos=false`): fall back to the
  circle, with a hint that real geometry needs an entertainment area selected.

## Verification

- `go test ./internal/mux/` — reveal ordering (forward/reverse/size axis),
  stagger width, hold level, axisValue z/size, compile round-trip with Z/Size.
- `go test ./internal/server/` — mux API against the fakeBridge pattern
  (`lights_resync_test.go:45-130`): GET/PUT `/api/mux`, start/stop/off,
  presets CRUD, and that PUT applies `transition_ms` live (sink setter).
- E2E in this environment: fake bridge (`.vibe/fakebridge`) + built binary +
  Playwright driving `/app.html` → playground tab → toggle reveal → assert
  `PUT /api/mux` and per-light PUTs in the fake's log + screenshot. Recipe:
  e2e report §6.2.

## Non-goals

- Live presence/where-you-sit detection (needs the Bridge Pro's MotionAware;
  area-level only even then — see research notes). Seat presets (named
  coordinates in the normalized space that a reveal can aim at) are a
  follow-up, not this ticket.
- DTLS output for the mux (plan 05 Phase 2) — REST at ≤10 Hz is fine for a
  reveal; lamp delay dominates anyway.

## Revision (user review, 2026-12-06)

The first implementation had the Playground inject a `reveal` lane into the
mux document — which repurposed the temporary "Salon warm pulse" demo document
and derived brightness from the light's previous on state. Revised design:

- The walk is a **server-side behavior of room toggles**, not a mux lane:
  `room_toggle` (Lights tab) with reveal enabled starts a walk that applies
  the room's on/off over all the room's lights in positional order, applying
  the configured brightness/color per light. Off walks in reverse.
  `room_brightness` during an active walk is ignored (the walk owns it).
- Settings are global and server-side (`reveal.json`, `/api/reveal`),
  previewed from the Playground via `POST /api/reveal/walk`.
- The mux `reveal` effect remains available in the lane mixer as an ordinary
  effect; the Playground never edits the mux document anymore.

## Revision 2 (refinement + design review, 2026-12-06)

Two review agents (refinement with simulator repro, adversarial design
review) plus user testing on the lights-profile deployment produced these
changes:

- **Positions without an engine or a selected area.** `lightctl.Service.
  AreaPositions` reads `entertainment_configuration` + `entertainment`
  resources over plain CLIP REST (cached 30 s, service→light resolution
  cached) — the walk uses real area geometry on `--profile=lights` where the
  Sync tab is disabled. `positionMapFor` merges candidates deterministically:
  engine-selected area first (full profile), then REST areas sorted by id,
  best room-overlap first, per-light fallback across areas; the synthetic
  circle is only for lights no area knows. The view reports `area_source`
  (engine | bridge | fallback) so the UI can say why the layout looks as it
  does instead of showing a dead-end error.
- **Error semantics:** walk endpoint is async (204 in <1 ms, was ~0.8 s of
  blocking bridge reads), 405 on wrong method, 404 JSON for unknown rooms,
  400 for invalid axis/direction/color on PUT (numbers still clamp), 502 with
  a stable "bridge unreachable" message instead of raw dial errors, WS
  room_toggle falls back to a plain SetRoomOn if walk resolution fails (a
  toggle never silently no-ops).
- **Walk marker race fixed:** markers are registered synchronously keyed by
  `gl:<rid>`/`room:<name>` before any bridge reads, so the room_brightness
  that lights.js sends right after room_toggle is swallowed from the first
  moment. Overlapping toggles cancel the previous walk (per-key cancel func)
  instead of racing.
- **Latency:** walk steps dispatch on a timer (no per-step wait on the
  slowest PUT — measured 203 ms → 50 ms step period), bridge HTTP transport
  pool bounded (16 conns/host) instead of default 2 idle / unlimited total,
  `/api/reveal` reads use a 2 s-cached light list (was ~8 bridge GETs per
  300 ms poll → ~25 req/s), playground polls at 500 ms and no longer stomps
  controls mid-edit.
- **Capability guards:** walk-on sends brightness only to dimmable lights and
  color only to colorable ones.
- **Size axis:** forward = big→small (descending), matching the UI label.
- Playground gained a room picker (any room, not just Salon).
- Server pushes `reveal_walk` started/done WS frames for UIs.
