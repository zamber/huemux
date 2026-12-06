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

- commit 9e3ca1c
- refinement round 2 (a8c4c70 + 9e3ca1c), reviewed by refinement agent (simulator repro) + adversarial design review; see Corrections/Refinement sections and plans/06 Revision 2. Simulator e2e (--profile=lights, scripts/fakebridge): /api/reveal returns area_source=bridge with real x/y/z has_position=true (no engine, no selected area); walk 204 in 0.9ms; unknown room 404 JSON; bad axis 400; GET walk 405; Playwright: room picker, no error-line, axis switch re-ranks map at real coords, Walk on lights all 4 lights at configured 70%; walk dispatch order asserted in Go tests (-count=5). CI green; v0.0.5-alpha.12 auto-deployed to lights.lan via huemux-autodeploy timer path; /api/reveal on lights.lan shows area_source=bridge, all 9 Salon lights has_position=true
