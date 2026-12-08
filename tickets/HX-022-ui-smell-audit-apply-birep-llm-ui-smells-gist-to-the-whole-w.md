# HX-022 — UI smell audit: apply birep LLM-UI-smells gist to the whole web UI (umbrella)

Type: feature
Severity: —
Status: done
Date: 2026-12-08
Links: plans/08-ui-smell-guidelines.md, HX-023, HX-024, HX-025, HX-026, https://gist.github.com/birep/bb865b2799d3f86d55fde62d7911afbb
Plan: plans/08-ui-smell-guidelines.md

## Goal

Apply the gist's smell taxonomy (eyebrows, leakage, pulsing badges, aurora gradients, card inception, emoji, marketing copy) to every huemux web page, verified by before/after screenshots in light+dark. Implemented via HX-023..HX-026; ships as v0.0.5-alpha.13.

## Steps

1. (fill in)

## Verification evidence

- (fill in: commands run + outcome, labelled unit / e2e / vdev / browser / hardware)

## Outcome

- commit c732c3c
- go vet + go test ./... ok; check-i18n 25/25; android build ok; Playwright final pass on fakebridge :7654 — all tabs light+dark desktop+mobile screenshots in ~/huemux-ui-audit/{before,after}; zero console errors; lamp toggle/slider, room collapse, dropdown, RTL, simple theme, mux start/stop, sync LIVE verified
