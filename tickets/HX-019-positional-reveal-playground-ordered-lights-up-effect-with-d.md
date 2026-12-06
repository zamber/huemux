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

- commit 1db9e94
- corrected per user review (see Corrections section): walk is server-side on room_toggle over ALL room lights in positional order applying configured brightness (not previous on value); off walks reverse; room_brightness swallowed during walk; settings in reveal.json via /api/reveal; Playground no longer touches /api/mux. Tests: TestRevealWalkOnRoom/TestRevealWalkOff (PUT order+bodies vs fakeBridge), TestRevealAPI, TestOrderRoomLights, TestRevealValidate; golangci-lint 0 issues; check-i18n 0 problems; Playwright e2e vs scripts/fakebridge: Lights-tab Salon room-card click -> WS room_toggle -> staggered PUTs light-3,light-1,light-2 (size order); Playground Walk-on -> 'reveal walk room=Salon on=true lights=4 stagger=100ms'
