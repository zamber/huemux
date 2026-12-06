# HueMux ticketing — convention and flow

**Date:** 2026-12-06. **Type:** process (docs + tooling only; no code changes with
this file). **Status:** active.

HueMux tracks work as **HX-### tickets** in `tickets/HX-###-<slug>.md`, one file per
ticket, numbered sequentially. The ledger table lives in
[`tickets/INDEX.md`](INDEX.md). This mirrors the conventions used on this machine's
other projects: deckstack's `docs/tickets/YYYY-MM-DD-*.md` (DS-### tickets on
`vibe/impl-ds-###` branches, merged to main with the commit hash recorded in the
ticket) and salon-deck's `TICKETS.md` (ID | State | Title | Evidence) plus
`tools/salon_ticket.py` helper.

`issues/` stays what it was — the 2026-08-02 exploratory audit's raw findings. The
HX-001…HX-017 tickets are the triaged form of those findings and link back to the
issue files; new work starts at HX-018.

## Ticket lifecycle (states)

| State | Meaning |
|---|---|
| `proposed` | Ticket file created from the template; not yet argued with. |
| `planned` | A design doc in `plans/` is linked in the ticket's `Plan:` field. Feature tickets need one; small bugs may go straight to `approved`. |
| `approved` | Plan (or fix approach) reviewed and accepted. Implementation may start. |
| `in-progress` | Work happening on branch `vibe/impl-hx-###-<slug>`. |
| `blocked` | Name the blocker in the ticket. |
| `done` | Merged to `main`; the ticket records the commit hash and verification evidence. |

Closure rule (from the salon-deck convention): a ticket moves to `done` only with
committed evidence — tests run, and for UI work a browser-driven check where one
exists. `INDEX.md` is updated in the same commit that changes a ticket's state.

## Ticket fields (plain markdown front matter, in order)

| Field | Meaning |
|---|---|
| `# HX-### — <title>` | One-line title. |
| `Type:` | `bug` · `feature` · `test` · `docs` · `process` |
| `Severity:` | bugs: `critical` · `high` · `medium` · `low`; others: `—` |
| `Status:` | one of the states above |
| `Date:` | date opened |
| `Links:` | related tickets, `issues/` findings, `plans/` docs, external URLs |
| `Plan:` | for features: `plans/NN-….md` |

Then sections: `## Goal`, `## Steps` (runnable where possible),
`## Verification evidence` (commands run + outcome; label e2e/vdev/browser evidence as
such), `## Outcome`.

## How work flows

```sh
# 1. propose
python3 scripts/ticket.py new --title "Positional reveal playground" --type feature
# 2. plan (feature tickets) — write plans/NN-….md, link it: edit the ticket Plan: field
# 3. review — human reviews ticket + plan, sets Status: approved
# 4. implement
python3 scripts/ticket.py move HX-019 in-progress   # optional bookkeeping
git checkout -b vibe/impl-hx-019-positional-playground
#    … code + go test ./... + browser/vdev evidence …
git commit … && git push -u origin vibe/impl-hx-019-positional-playground
#    merge to main, then:
python3 scripts/ticket.py done HX-019 --commit <sha> --evidence "go test ./... ok; …"
```

Small fixes may skip the branch and land directly on `main` (the repo's history is
mostly direct commits), but the ticket still gets `done` + commit + evidence.

## Helper script

`scripts/ticket.py` (stdlib-only, offline) creates, lists, shows, and transitions
tickets from `tickets/TEMPLATE.md`:

```sh
python3 scripts/ticket.py new --title "…" [--type bug] [--severity high] [--links HX-001] [--dry-run]
python3 scripts/ticket.py list
python3 scripts/ticket.py show HX-019
python3 scripts/ticket.py set HX-019 Status in-progress
python3 scripts/ticket.py done HX-019 --commit abc1234 --evidence "go test ./... (42 ok)"
```

The script never touches the network or the bridge.
