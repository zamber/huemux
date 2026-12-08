# HX-024 — lights page: flatten card nesting, de-eyebrow scene headers, trim hints

Type: feature
Severity: —
Status: done
Date: 2026-12-08
Links: HX-022, plans/08-ui-smell-guidelines.md
Plan: plans/08-ui-smell-guidelines.md

## Goal

Fix gist smells in web/lights.html|css|js only; use existing i18n keys only.

## Steps

1. (fill in)

## Verification evidence

- (fill in: commands run + outcome, labelled unit / e2e / vdev / browser / hardware)

## Outcome

- commit 788a2ec
- make dev + go vet + go test ./... ok; check-i18n 25/25; Playwright on fakebridge :7662 — room-card is a divider section (radius 0, border-top 1px), h2 not uppercase, conn-dot hidden when connected, lamp toggle + collapse + filter dropdown + RTL + simple theme verified; screenshots ~/huemux-ui-audit/after/
