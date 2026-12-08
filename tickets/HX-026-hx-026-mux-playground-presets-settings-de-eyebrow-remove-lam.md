# HX-026 — mux/playground/presets/settings: de-eyebrow, remove lamp glow orbs, real placeholders, de-leak settings copy + tailnet placeholder

Type: feature
Severity: —
Status: done
Date: 2026-12-08
Links: HX-022, plans/08-ui-smell-guidelines.md
Plan: plans/08-ui-smell-guidelines.md

## Goal

Fix gist smells in web/mux.*, playground.*, node-editor.*, settings.* only; no i18n dir edits.

## Steps

1. (fill in)

## Verification evidence

- (fill in: commands run + outcome, labelled unit / e2e / vdev / browser / hardware)

## Outcome

- commit c22a256
- make dev + go vet + go test ./... ok; check-i18n 25/25; Playwright :7664 — no eyebrow styling, lamp/dot box-shadow none, no radial backdrop or .lamp-z, placeholders 'Wczytaj preset…'/'Obszar rozrywki…' in pl, settings fully translated with neutral placeholder (no tail8c20cd anywhere), mux Start still inverts, zero console errors; orchestrator final pass re-verified on :7654
