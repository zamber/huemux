# Plan 08 — Apply the "LLM UI Smells" guidelines to the HueMux web UI

**Date:** 2026-12-08. **Status:** approved (user-requested). **Tickets:** HX-022
(umbrella) + HX-023…HX-026 (per-area implementation).

**Source guidelines:** https://gist.github.com/birep/bb865b2799d3f86d55fde62d7911afbb
("LLM UI Smells & How to Avoid Them"). Summary rule: *if a design choice only
exists to announce that the creator knew how to make it, delete it.* Every
pixel must be motivated — orient the user, communicate state, or reduce
friction.

**Baseline evidence:** before screenshots of every tab (lights, sync, mux,
playground, presets, settings) in light and dark mode, desktop 1440x900 and
mobile 390x844, captured against `scripts/fakebridge` and stored in
`~/huemux-ui-audit/before/` (not committed — they contain a fake LAN address).
After screenshots go to `~/huemux-ui-audit/after/` the same way.

## Smell catalog found in `web/` (gist §3 → evidence → fix)

### Smell 1 — monospace/uppercase "eyebrows" above headers
- `web/style.css:32` — every `h2` is uppercase + letter-spacing.
- `web/shared/theme.css:415` — `.scenes-room-header` same treatment.
- `web/lights.css:255` — `.scenes-section h2` same.
- `web/mux.css:46-48` — `.eyebrow` class; `web/mux.html:46` uses it ("SALON").
- `web/playground.css:31-33` `.eyebrow`, `:158` `#pg-room`; `web/playground.html:43`.
- `web/mux.css:416-417` — another uppercase label.
- **Fix:** drop the uppercase/letter-spacing/eyebrow styling everywhere; keep
  the plain text as an ordinary small muted label (or fold into the heading).
  Genuine data (serial numbers, terminal output) may stay monospace — none of
  these qualify.

### Smell 2 — context leakage in copy
- `web/app.js:807` — sync status grid prints the raw bridge IP
  (`s.snapshot.BridgeIP`) into the UI. On a real LAN that is internal
  infrastructure detail; the connected/disconnected state is what matters.
  **Fix:** drop the IP from the row (keep state + handshake), or move it behind
  the existing diagnostics report (`/api/diagnostics` already has it).
- `web/app.js:228-229` — area `<option>` can render raw i18n key paths
  (`sync.configTypeScreen · sync.status.channels` observed in a before
  screenshot) because the areas render before the dictionary resolves.
  **Fix:** render dynamic strings only after `HueMuxI18n` is ready and re-render
  on `huemux:langchange` (same class of bug AGENTS.md already warns about for
  dynamic strings).
- `web/settings.html:80,84,86-92` — "Allowed hosts" / "Use this host" / the
  whole hint paragraph are hardcoded English with no `data-i18n` (visible in a
  Polish UI in the before screenshots). **Fix:** proper i18n keys.
- `web/settings.html:87` — placeholder contains a real tailnet hostname
  (`luna-prime.tail8c20cd.ts.net`). AGENTS.md: the repo is public, never commit
  LAN/tailnet names. **Fix:** neutral example placeholder.
- `web/shared/i18n/en.json` `theme.titleEffectsOn/Off` — "bring back gradients
  and shadows" leaks implementation detail into a tooltip. **Fix:** "Visual
  effects: on/off" style copy.
- `web/settings.js:184,278,397,406,414,469,472,491,539` and
  `web/mux.html` / `web/playground.html` status text — assorted hardcoded
  English. **Fix:** use existing i18n keys where they exist; collect any
  genuinely missing keys in the report for the follow-up pass (HX-021 covers
  full mux i18n — out of scope here).

### Smell 3 — pulsing badges / fake telemetry
- `web/style.css:96-104` — `.live-badge` ("● LIVE") pulses forever while
  shown. It is only unhidden while a stream is active (in-flight), so the
  badge itself is motivated; the infinite opacity pulse is not needed for an
  in-flight state. **Fix:** keep the badge only while streaming, drop the
  pulse animation (static pill).
- `web/style.css:88-93` + `web/lights.css:11-15` — `.dot.ok` green connection
  dot is shown perpetually while connected (normal, perpetual state — visible
  top-right in before screenshots). **Fix:** dot only appears for non-default
  states (warn/disconnected); when connected, show nothing.

### Smell 4 — gradient/glow monoculture ("aurora" blobs)
- `web/shared/theme.css:237-259,422-435` — `.light-card-gradient`: a per-card
  blurred (blur(50px), 24px on coarse pointers) colour wash behind every light
  card. Pure ambience; the light's colour is already carried by the tinted
  left border + colour swatch (that is exactly what `data-simple` reduces it
  to). **Fix:** remove the blurred wash by default; keep tinted border + swatch
  in all themes. Keep the `data-simple` perf switches for shadows/transitions.
- `web/mux.js:208` — lamp orbs get `box-shadow: 0 0 15px 2px <color>` glow.
  `web/mux.css:117` — `.dot.on` has `box-shadow: 0 0 8px var(--success)`.
  `web/playground.css:44` — `radial-gradient` room glow behind the map;
  dashed circles around lamps are decorative. **Fix:** flat filled circles with
  a solid border (state via fill/opacity, per AGENTS.md "contrast carries
  meaning"); remove the glow shadows and the radial backdrop.
- Keep: the range-slider fill "gradient" (`theme.css:284`) is a functional
  level indicator, not decoration.

### Smell 5 — card inception
- `web/lights.css:70-138` — `.room-card` (bordered card) contains `.light-card`
  (bordered card) contains scenes strip. Also an aggregate "all lights" tile
  above. **Fix:** flatten one level: room becomes a section separated by a
  divider rule + header row, light tiles keep their border (they are the
  primary controls). Aggregate tile stays compact. Do not wrap sections in
  sections.

### Smell 6 — emoji in UI controls
- `web/shared/header.js:77` 🔒 logout, `:79` ✨ effects toggle,
  `:169` 🌓/☀️/🌙 theme button. **Fix:** inline SVG icons, single stroke
  weight, `stroke="currentColor"` (match the existing `.scene-chip-star svg`
  pattern and `web/shared/icon*.svg`). ✕/→ typographic glyphs are fine.
- `web/mux.html:73` — "＋ Add layer" fullwidth plus. **Fix:** plain "+" or an
  SVG plus icon.

### Smell 7 — performative/redundant copy
- `web/node-editor.html:203-204`, `web/node-editor.js:450,462` — disabled
  selects labelled `-- Load --` / `-- Area --` (instruction-as-label).
  **Fix:** real placeholder copy ("Load preset…" / "Entertainment area…")
  via i18n keys.
- `web/playground.html:57` — long hint paragraph under the map repeating what
  the map shows. `web/settings.html` — multi-sentence hints under every
  control. **Fix:** trim to one short clause where the control is
  self-explanatory; keep hints only where they carry real instruction (e.g.
  DTLS EMS hint).
- `web/shared/i18n/en.json` `settings.languageHint` — "Translations other than
  English are machine generated" is meta/backend copy. **Fix:** drop the
  machine-generated clause or shorten to a neutral hint.

### Smell 8 — wrong aesthetic register
- The palette is already grounded (near-black / warm paper, single blue
  accent `--accent` #7AA5F2/#2c56b8 — not the indigo monoculture). Keep it.
  No oatmeal-serif pivot. Fira Code everywhere stays (AGENTS.md settled rule).

## Constraints (all agents)

- AGENTS.md "UX rules" remain settled and win on conflict: contrast carries
  meaning (state via weight/fill/outline/opacity, never colour alone),
  outlines over fills, Fira Code in form controls (`font-family: inherit`
  already in theme.css — new controls must not regress it), dropdowns anchor
  to their trigger, bottom nav fixed with body padding, palette and effects
  are two independent controls.
- The frontend is embedded: after any `web/` change the binary must be
  rebuilt (`make dev`) before browser verification; confirm the server serves
  the new file (`curl -s localhost:PORT/shared/x.js | grep -c <newstring>`) and
  force-reload the frame (`{cache:'reload'}`) — stale-cache false positives
  have bitten before.
- `scripts/check-i18n.py` must pass: every new `en.json` key must be added to
  **all 25** locale files (pl-PL with a real Polish translation; other locales
  may carry the English string until the machine-translation pass — structure
  check only). No bidi control chars, keep `{placeholders}` and KEEP terms.
- Do not commit LAN addresses, tailnet names, or hostnames (repo is public).
- No new dependencies; plain HTML/CSS/JS, no build step. Vendor dir untouched.
- WebSocket liveness pattern (`ws-liveness.js`, `onStale`) must keep working on
  every page that opens `/ws` — don't break socket setup while editing markup.
- Verification: `make dev`, `go vet ./...`, `go test ./...`,
  `python3 scripts/check-i18n.py`, then Playwright against a local instance
  (`scripts/fakebridge` + `./huemux` with an isolated `XDG_CONFIG_HOME`) —
  screenshots light+dark, desktop+mobile, before/after comparison.

## Work split (one subagent each, disjoint file sets)

| Ticket | Agent | Files |
|---|---|---|
| HX-023 | shared-chrome | `web/shared/**` (incl. all `i18n/*.json`), `web/app.html`, `web/auth.html`, `web/auth.js` |
| HX-024 | lights-page | `web/lights.html`, `web/lights.css`, `web/lights.js` |
| HX-025 | sync-page | `web/sync.html`, `web/style.css`, `web/app.js`, `web/music.js`, `web/capture-worker.js` |
| HX-026 | mux-playground-settings | `web/mux.*`, `web/playground.*`, `web/node-editor.*`, `web/settings.*` |

HX-023 runs first (it owns the i18n files and pre-adds any new keys the others
will need). HX-024…026 then run in parallel with the i18n dir frozen: use
existing keys only; report missing keys instead of adding them.
