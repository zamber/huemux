# HX-020 — Mux overhaul: usable e2e effect mixer (catalog, config, chaining, touch-safe editor)

Type: feature
Severity: —
Status: done
Date: 2026-12-06
Links: plans/05-multiplexer.md, plans/07-mux-usability.md, HX-019
Plan: plans/07-mux-usability.md

## Goal

Make the mux actually usable: effects properly exposed and configurable, lanes chainable, node-graph editing behind a library abstraction tested with different touch-friendly implementations (litegraph vs custom d3/SVG), verified e2e with a virtual bridge/device and browser control.

## Steps

1. (fill in)

## Verification evidence

- (fill in: commands run + outcome, labelled unit / e2e / vdev / browser / hardware)

## Outcome

- commit b9b652e
- go test ./... ok incl. new internal/server/mux_api_test.go (GET/PUT/start/stop/off/presets CRUD, 400/409, live transition_ms=777); video provider wired from engine zone colors; mux re-attaches on select_area; slider-touch.js on mux.html; node-editor pinch fixed (own pointer map, touch-action pan-y); check-i18n 0 problems; e2e same recipe as HX-019. Deferred to HX-021: full mux i18n, graph-canvas.js abstraction; DTLS mux sink stays deferred (plan 07)
