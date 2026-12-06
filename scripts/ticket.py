#!/usr/bin/env python3
"""Create, list, show, and transition HueMux HX-### tickets.

Convention: tickets/README.md. Tickets live in tickets/HX-###-<slug>.md.

Usage:
    python3 scripts/ticket.py new --title "Positional reveal playground" \
        [--type feature] [--severity high] [--links "HX-001, plans/06-x.md"] [--dry-run]
    python3 scripts/ticket.py list
    python3 scripts/ticket.py show HX-019
    python3 scripts/ticket.py set HX-019 Status in-progress
    python3 scripts/ticket.py done HX-019 --commit abc1234 --evidence "go test ./... ok"

Stdlib-only and fully offline: never touches the network or the bridge.
"""

from __future__ import annotations

import argparse
import datetime
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TICKET_DIR = ROOT / "tickets"
TEMPLATE = TICKET_DIR / "TEMPLATE.md"
INDEX = TICKET_DIR / "INDEX.md"
ID_RE = re.compile(r"^HX-(\d{3})")
STATES = ("proposed", "planned", "approved", "in-progress", "blocked", "done")
TYPES = ("bug", "feature", "test", "docs", "process")
SEVERITIES = ("critical", "high", "medium", "low", "—")


def slugify(title: str) -> str:
    s = re.sub(r"[^a-z0-9]+", "-", title.lower()).strip("-")
    return s[:60].strip("-") or "ticket"


def tickets() -> list[tuple[int, Path]]:
    out = []
    if TICKET_DIR.is_dir():
        for p in TICKET_DIR.iterdir():
            m = ID_RE.match(p.name)
            if m and p.is_file() and p.name != "TEMPLATE.md":
                out.append((int(m.group(1)), p))
    return sorted(out)


def next_id() -> int:
    ids = [n for n, _ in tickets()]
    return (max(ids) + 1) if ids else 1


def head_field(text: str, field: str) -> str:
    m = re.search(rf"^{re.escape(field)}:\s*(.*)$", text, re.M)
    return m.group(1).strip() if m else ""


def cmd_new(args: argparse.Namespace) -> int:
    n = args.id if args.id else next_id()
    tid = f"HX-{n:03d}"
    title = args.title
    path = TICKET_DIR / f"{tid}-{slugify(title)}.md"
    if path.exists() and not args.dry_run:
        print(f"error: {path.name} already exists", file=sys.stderr)
        return 1
    today = datetime.date.today().isoformat()
    content = TEMPLATE.read_text()
    content = (content
               .replace("{id}", f"{n:03d}")
               .replace("{title}", title)
               .replace("{type}", args.type)
               .replace("{severity}", args.severity)
               .replace("{date}", today)
               .replace("{links}", args.links or "—")
               .replace("{plan}", args.plan or "—")
               .replace("{goal}", args.goal or "(fill in)"))
    if args.dry_run:
        print(f"# would write {path.relative_to(ROOT)}:\n")
        print(content)
        return 0
    TICKET_DIR.mkdir(exist_ok=True)
    path.write_text(content)
    print(f"wrote {path.relative_to(ROOT)}")
    return 0


def cmd_list(args: argparse.Namespace) -> int:
    for n, p in tickets():
        t = p.read_text()
        title = re.match(r"^#\s+(.*)$", t, re.M)
        print(f"{p.name.split('-', 1)[0]:<7} {head_field(t, 'Status'):<12} "
              f"{head_field(t, 'Type'):<8} {head_field(t, 'Severity'):<8} "
              f"{title.group(1) if title else p.name}")
    return 0


def cmd_show(args: argparse.Namespace) -> int:
    for n, p in tickets():
        if p.name.startswith(args.id + "-") or p.name == args.id + ".md":
            print(p.read_text())
            return 0
    print(f"no ticket {args.id}", file=sys.stderr)
    return 1


def set_field(text: str, field: str, value: str) -> str:
    pat = rf"^{re.escape(field)}:\s*.*$"
    new = f"{field}: {value}"
    if re.search(pat, text, re.M):
        return re.sub(pat, new, text, count=1, flags=re.M)
    return text.rstrip("\n") + f"\n{new}\n"


def find(args_id: str) -> Path | None:
    for n, p in tickets():
        if p.name.startswith(args_id + "-") or p.name == args_id + ".md":
            return p
    return None


def cmd_set(args: argparse.Namespace) -> int:
    p = find(args.id)
    if not p:
        print(f"no ticket {args.id}", file=sys.stderr)
        return 1
    text = p.read_text()
    field, value = args.field, args.value
    if field == "Status" and value not in STATES:
        print(f"Status must be one of {STATES}", file=sys.stderr)
        return 1
    p.write_text(set_field(text, field, value))
    print(f"{p.name}: {field}: {value}")
    return 0


def cmd_done(args: argparse.Namespace) -> int:
    p = find(args.id)
    if not p:
        print(f"no ticket {args.id}", file=sys.stderr)
        return 1
    text = set_field(p.read_text(), "Status", "done")
    if args.commit or args.evidence:
        outcome = f"\n## Outcome\n\n- commit {args.commit or '?'}\n- {args.evidence or ''}\n"
        text = re.sub(r"\n## Outcome\n.*$", outcome, text, flags=re.S)
        if "## Outcome" not in text:
            text = text.rstrip("\n") + "\n" + outcome
    p.write_text(text)
    print(f"{p.name}: Status: done (commit {args.commit or '?'})")
    return 0


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)

    n = sub.add_parser("new", help="create a ticket from TEMPLATE.md")
    n.add_argument("--title", required=True)
    n.add_argument("--id", type=int, default=None)
    n.add_argument("--type", default="feature", choices=TYPES)
    n.add_argument("--severity", default="—", choices=SEVERITIES)
    n.add_argument("--links", default="")
    n.add_argument("--plan", default="")
    n.add_argument("--goal", default="")
    n.add_argument("--dry-run", action="store_true")
    n.set_defaults(fn=cmd_new)

    sub.add_parser("list", help="list tickets").set_defaults(fn=cmd_list)

    s = sub.add_parser("show", help="show one ticket")
    s.add_argument("id")
    s.set_defaults(fn=cmd_show)

    st = sub.add_parser("set", help="set a header field, e.g. set HX-019 Status in-progress")
    st.add_argument("id")
    st.add_argument("field")
    st.add_argument("value")
    st.set_defaults(fn=cmd_set)

    d = sub.add_parser("done", help="mark done with commit + evidence")
    d.add_argument("id")
    d.add_argument("--commit", default="")
    d.add_argument("--evidence", default="")
    d.set_defaults(fn=cmd_done)

    args = ap.parse_args()
    return args.fn(args)


if __name__ == "__main__":
    sys.exit(main())
