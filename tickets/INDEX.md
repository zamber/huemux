# HueMux ticket ledger

One row per ticket in `tickets/HX-###-*.md`. Convention: `tickets/README.md`.
Update this table in the same commit that changes a ticket's state.

| ID | State | Type | Severity | Title |
|---|---|---|---|---|
| HX-001 | proposed | bug | critical | WebSocket frame size unbounded — local OOM risk |
| HX-002 | proposed | bug | medium | AGENTS.md says "no LICENSE" but LICENSE exists |
| HX-003 | proposed | bug | high | Bridge HTTPS uses InsecureSkipVerify without certificate pinning |
| HX-004 | proposed | bug | high | No linter configuration — only go vet and gofmt |
| HX-005 | proposed | bug | medium | Duplicate code between cmd/huemux and cmd/huemux-desktop |
| HX-006 | proposed | bug | high | Missing test coverage for critical packages |
| HX-007 | proposed | bug | medium | RELEASE-SIGNING-KEY.asc has restrictive permissions |
| HX-008 | proposed | bug | medium | CI Android verify job has incomplete path triggers |
| HX-009 | proposed | bug | medium | No Content-Security-Policy or security headers |
| HX-010 | proposed | bug | critical | CSRF on /api/config — any website can rewrite config |
| HX-011 | proposed | bug | critical | Unvalidated output_hz panics the server |
| HX-012 | proposed | bug | high | Data race on Stream.Sent and Stream.LastError |
| HX-013 | proposed | bug | critical | Frontend has no way to send auth token |
| HX-014 | proposed | bug | high | Android WebView JS bridge reachable from third-party pages |
| HX-015 | proposed | bug | high | Settings UI token generator has ~15 bits of entropy |
| HX-016 | proposed | bug | high | Concurrent SelectArea leaks DTLS stream and goroutines |
| HX-017 | proposed | bug | medium | broadcast() blocks all clients on slowest reader |
| HX-018 | done | process | — | Ticket systematization: HX tickets, plans, review and implementation flow |
| HX-019 | done | feature | — | Positional reveal playground: ordered lights-up effect with d3/SVG room visualization |
| HX-020 | done | feature | — | Mux overhaul: usable e2e effect mixer (catalog, config, chaining, touch-safe editor) |
| HX-021 | proposed | feature | — | Full mux page i18n + graph-canvas library abstraction evaluation (litegraph vs custom SVG) |
