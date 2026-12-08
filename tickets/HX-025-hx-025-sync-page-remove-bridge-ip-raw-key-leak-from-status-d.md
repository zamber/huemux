# HX-025 — sync page: remove bridge IP + raw-key leak from status, de-eyebrow, fix area-select i18n race

Type: feature
Severity: —
Status: done
Date: 2026-12-08
Links: HX-022, plans/08-ui-smell-guidelines.md
Plan: plans/08-ui-smell-guidelines.md

## Goal

Fix gist smells in web/sync.html, style.css, app.js, music.js, capture-worker.js only; no i18n dir edits.

## Steps

1. (fill in)

## Verification evidence

- (fill in: commands run + outcome, labelled unit / e2e / vdev / browser / hardware)

## Outcome

- commit 64d0c17
- make dev + go vet + go test ./... ok; check-i18n 25/25; Playwright :7663 (fakebridge) + netns DTLS run — area select reads 'Salon TV — ekran · 4 kanałów' in pl (no raw keys), status grid has no IP and translated area type, LIVE badge static while streaming, no uppercase h2, /ws opens, zero console errors; orchestrator final pass re-verified on :7654
