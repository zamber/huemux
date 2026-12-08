# HX-023 — shared chrome: SVG icons in header, de-eyebrow shared CSS, drop light-card gradient wash, fix conn-dot/live-badge, i18n copy fixes

Type: feature
Severity: —
Status: done
Date: 2026-12-08
Links: HX-022, plans/08-ui-smell-guidelines.md
Plan: plans/08-ui-smell-guidelines.md

## Goal

Fix all gist smells in web/shared/** + app.html + auth pages; own web/shared/i18n/** (all 25 locales) and pre-add keys other areas need.

## Steps

1. (fill in)

## Verification evidence

- (fill in: commands run + outcome, labelled unit / e2e / vdev / browser / hardware)

## Outcome

- commit 5ce9d7e
- make dev + go vet + go test ./... ok; check-i18n 25/25 ok; Playwright on fakebridge :7661 — header icons are SVG (no emoji), .light-card-gradient and .dot.ok display:none, theme titles resolve in pl locale; screenshots /tmp/hx023-shots/
