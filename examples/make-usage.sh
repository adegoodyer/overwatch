#!/usr/bin/env bash
# make-usage.sh <example repo> <dir> <state dir> - made-up usage of the example repo's projects, as the collector writes it
# (docs/usage.md), for this week and the one before. Point OVERWATCH_USAGE_DIR at <dir> and OVERWATCH_STATE_DIR at
# <state dir>, which says when the example's steps were finished.
set -euo pipefail
usage="usage: make-usage.sh <example repo> <dir> <state dir>"
repo=$(cd "${1:?$usage}" && pwd)
mkdir -p "${2:?$usage}" "${3:?$usage}"
python3 - "$repo" "$2" "$3" <<'PY'
import json, sys, time
from collections import defaultdict
repo, out, state = sys.argv[1:]
now = int(time.time()) // 3600 * 3600
start = now - 135 * 3600  # five and a half days into the week
iso = lambda hours: time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(start + hours * 3600))
# when it ran, the chat, where, millions of tokens written and how
runs = [
    (2, "a", "apps/ledger", 3, "opus"), (5, "b", "apps/wallboard", 5, "opus"), (26, "b", "apps/wallboard", 6, "opus"), (27, "c", "apps/rollouts", 2, "sonnet"),
    (50, "b", "apps/wallboard", 4, "opus"), (52, "a", "apps/ledger", 4, "agent"), (75, "d", "elsewhere", 2, "sonnet"), (98, "c", "apps/rollouts", 3, "opus"),
    (100, "a", "apps/ledger", 5, "opus"), (122, "a", "apps/ledger", 4, "opus"), (133, "b", "apps/wallboard", 2, "haiku"),
]
runs += [(h - 168, c, f, m * 0.8, k) for h, c, f, m, k in runs]
days = defaultdict(list)
for hour, chat, folder, millions, kind in runs:
    at = iso(hour)
    days[at[:10]].append({"hour": at[11:13], "session": chat, "folder": f"{repo}/{folder}", "touched": [], "model": {"sonnet": "claude-sonnet-5-6", "haiku": "claude-haiku-5-5"}.get(kind, "claude-opus-5-6"),
                          "effort": "medium" if kind == "sonnet" else "high", "agent": kind == "agent", "private": False, "requests": 9, "input": 0, "write_5m": 0, "write_1h": 0, "read": 0, "output": int(millions * 1e6)})
readings = [(h - 168, used * 0.8) for h, used in ((3, 6), (29, 26), (53, 41), (76, 44), (101, 58), (134, 74))] + [(3, 6), (29, 26), (53, 41), (76, 44), (101, 58), (134, 74)]
steps = [("wallboard", "0.1", 6), ("wallboard", "0.2", 28), ("wallboard", "1.1", 51), ("ledger", "0.1", 4), ("ledger", "0.2", 53), ("ledger", "1.1", 101), ("rollouts", "1.1", 30), ("wallboard", "1.2", 51 - 168), ("wallboard", "1.3", 30 - 168), ("wallboard", "2.1", 7 - 168)]
def put(path, what):
    with open(path, "w", encoding="utf-8") as f:
        json.dump(what, f)
for day, rows in days.items():
    put(f"{out}/{day}.json", {"version": 1, "rows": rows})
put(f"{out}/readings.json", {"version": 1, "failed": None, "readings": [{"at": iso(h), "week": used, "week_resets": iso(168 if h > 0 else 0)} for h, used in readings]})
names = {"a": ("Second provider format", 412_000), "b": ("On-call panel", 268_000), "c": ("Stuck rollouts", 96_000), "d": ("Rename the runners", 41_000)}
put(f"{out}/chats.json", {"version": 1, "chats": {c: {"name": n, "private": False, "at": iso(134), "context": k} for c, (n, k) in names.items()}})
put(f"{state}/usage.json", {"steps": [{"Project": f"example/{p}", "Key": k, "Label": k, "At": iso(h)} for p, k, h in steps]})
PY
