# 07 — Mux usability: make the mixer work end-to-end

Status: proposed (ticket HX-020). Supersedes the "phase 2" ambitions of
`plans/05-multiplexer.md` with a scoped, verifiable increment.

## What is broken today (verified in code, see research notes)

1. **Mux light positions are a synthetic circle** — fixed by plan 06's
   `resolveMuxLights` change (real channel positions + size rank). Shared.
2. **Video provider never wired** — `muxrun.Providers.Video` is nil everywhere,
   so `video` sources and `video_map` are always dead. Wire it in
   `attachMux` from `engine.Snapshot().Zones` (per-light R/G/B) when an engine
   exists.
3. **`output.transition_ms` edits don't apply until restart** — the sink is
   built once with the loaded document's value (`mux_api.go:60`). Add
   `Sink.SetTransitionMS` and call it from `PUT /api/mux`.
4. **Touch**: `mux.html` lacks `slider-touch.js` (sliders fire saves on swipe);
   the Presets node editor's pinch zoom is dead code (`_pointer_ids` never
   populated) and the canvas's blanket `touch-action:none` blocks scrolling.
5. **No server-level mux API tests**; mux UI strings are hardcoded English.
6. The litegraph node editor edits `/api/presets` (the music preset DAG), not
   `/api/mux` — two graph systems, one canvas UI. Confusing but functional;
   keep the split, document it.

## Scope for this ticket

- Fix 1–3 (shared with plan 06 / small), plus `slider-touch.js` in mux.html.
- **Graph-editor library abstraction**: introduce `web/shared/graph-canvas.js`
  — a tiny adapter interface (`mount(canvas)`, `loadGraph(json)`,
  `onChange(cb)`, gesture ownership: one-finger drag on empty canvas = pan,
  two-finger = pinch-zoom, `touch-action: pan-y` on the canvas so the page
  still scrolls, `none` only on drag handles) with the litegraph
  implementation behind it. Patch `node-editor.js` to populate the pointer
  map (fixing pinch) and set `touch-action` per litegraph's own option
  (`canvas.style.touchAction = 'pan-y'` unless a drag is active on a node).
  The lane mixer stays the default mux UI; the abstraction exists so a second
  implementation (e.g. a small d3/SVG graph) can be swapped in and tested
  without touching page code. Evaluate litegraph vs a minimal custom SVG
  graph with Playwright **touch emulation** (tap-drag on empty canvas must
  scroll the page, drag on a node must move the node, two-finger pinch must
  zoom); pick whichever passes, record the decision here.
- i18n: move mux.html/mux.js UI strings to `data-i18n` + en.json keys.
- Tests: `internal/server/mux_api_test.go` (fakeBridge pattern) covering
  GET/PUT/start/stop/off/presets incl. 400/409/503 paths and live
  transition_ms; mux core tests for the video provider wiring are in
  muxrun tests.
- E2E: fake bridge + Playwright (recipe in e2e report §6.2): load mux tab,
  add a lane via UI, Start, assert light PUTs in the fake log and
  `/api/mux/state.running`; drive the node editor with touch gestures.

## Explicitly deferred

- DTLS sink for the mux (plan 05 Phase 2): REST ≤10 Hz is enough for timer/
  sound effects; the reveal sweep is slow by nature. Revisit if fast chase
  over the mux is wanted — lamp transition time (~100–300 ms) makes >10 Hz
  pointless anyway.
- Lowering mux Documents into the preset DAG for a unified graph view:
  possible (plan 05 notes the document is already a tiny DAG) but not needed
  for usability.
- Full mux i18n into all 26 locales: en keys only; machine translation pass is
  a separate docs ticket.

## Risk note (from the owner)

The multiplexer may be overkill given lamp delay and pipeline processing time;
the alpha music presets with beat detection worked well. Mitigation: the mux
stays REST-based and slow-rate by design; the playground (HX-019) is the
primary surface for the new positional effects, and it drives mux lanes, so
both paths converge on the same document model. If e2e shows the lane mixer
adds no value over presets, demote the mux tab and keep the playground.
