# HX-019 — Positional reveal playground: ordered lights-up effect with d3/SVG room visualization

Type: feature
Severity: —
Status: done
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
