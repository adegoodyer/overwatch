#!/usr/bin/env python3
"""Collects what Claude Code used, for Overwatch's Usage page.

The hook beside this file (claude-sessions.py) starts it in the background when a
turn ends, at most every 15 minutes, once ~/.local/state/overwatch/usage (or
OVERWATCH_USAGE_DIR) exists. Overwatch reads what it writes there:

  readings.json    how much of the weekly allowance was used and when, as Claude Code's
                   own /usage says, and the last time that failed
  YYYY-MM-DD.json  the tokens of a UTC day by hour, session, folders, model and effort
  chats.json       each session's name and how much context it carries

Those are figures, folders and the names of sessions, never the text of one. What it
needs for itself, such as how far it has read each transcript, is kept in a folder
beside that one, which Overwatch isn't given.

Usage in the folders of OVERWATCH_USAGE_PRIVATE and OVERWATCH_SESSIONS_SKIP
(separated by ":") is counted without the folder or the session's name.
"""
import fcntl
import glob
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import time
from datetime import datetime, timedelta, timezone
from zoneinfo import ZoneInfo

HOME = os.path.expanduser("~")
CLAUDE = os.environ.get("CLAUDE_CONFIG_DIR") or os.path.join(HOME, ".claude")
OUT = os.path.expanduser(os.environ.get("OVERWATCH_USAGE_DIR") or "~/.local/state/overwatch/usage").rstrip("/")
OWN = OUT + "-collector"
LEFT_OUT = [os.environ.get(n) or "" for n in ("OVERWATCH_USAGE_PRIVATE", "OVERWATCH_SESSIONS_SKIP",
                                               "CLAUDE_PLUGIN_OPTION_PRIVATE_FOLDERS", "CLAUDE_PLUGIN_OPTION_SKIP_FOLDERS")]
PRIVATE = [os.path.realpath(os.path.expanduser(p.strip())) for p in ":".join(LEFT_OUT).split(":") if p.strip()]
DAYS = 35  # a little more than Claude Code keeps transcripts for
DEPTH = 5  # folders below the top of a repo, enough to tell the projects in it apart
TOUCHED = 10  # the last different folders a session worked in: with 3, shared folders often pushed out the one that names the project
MONTHS = {m: i + 1 for i, m in enumerate("Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec".split())}
VERSION = 1


def load(path, other):
    try:
        with open(path, encoding="utf-8") as f:
            d = json.load(f)
        return d if isinstance(d, type(other)) else other
    except (OSError, ValueError):
        return other


def save(path, data):
    fd, tmp = tempfile.mkstemp(dir=os.path.dirname(path), prefix=".")
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, separators=(",", ":"))
    os.replace(tmp, path)


def stamp(at=None):
    return (at or datetime.now(timezone.utc)).strftime("%Y-%m-%dT%H:%M:%SZ")


# --- the allowance


def resets(text, now):
    """The time in "Dec 29, 5am (Europe/London)" or "8:40pm (Europe/London)": the next one after now."""
    m = re.match(r"(?:([A-Z][a-z]{2}) (\d{1,2}),? (?:at )?)?(\d{1,2})(?::(\d\d))?\s*([ap]m) \(([\w/+-]+)\)", text)
    if not m:
        return None
    month, day, hour, minute, half, zone = m.groups()
    here = now.astimezone(ZoneInfo(zone))
    at = here.replace(hour=int(hour) % 12 + (12 if half == "pm" else 0), minute=int(minute or 0), second=0, microsecond=0)
    if month:
        at = at.replace(month=MONTHS[month], day=int(day))
        if at < here - timedelta(days=2):  # January, read in December
            at = at.replace(year=at.year + 1)
    elif at < here:
        at += timedelta(days=1)
    return stamp(at.astimezone(timezone.utc))


def parse(text, now):
    """What /usage says about the plan. Only the week is needed, so without it there is no reading."""
    out = {"at": stamp(now)}
    for name, key in (("Current session", "session"), ("Current week (all models)", "week")):
        m = re.search(rf"^{re.escape(name)}: (\d+(?:\.\d+)?)% used(?: · resets (.+))?$", text, re.M)
        if m:
            out[key] = float(m.group(1))
            out[key + "_resets"] = resets(m.group(2), now) if m.group(2) else None
    if "week" not in out:
        raise ValueError("no weekly figure in what /usage said")
    return out


def reading():
    claude = shutil.which("claude") or os.path.join(HOME, ".local", "bin", "claude")
    # hooks run for this one too: the variable tells the one beside this file to leave it alone
    r = subprocess.run([claude, "-p", "/usage", "--output-format", "json", "--no-session-persistence"], cwd=OWN, stdin=subprocess.DEVNULL,
                       capture_output=True, text=True, timeout=60, env={**os.environ, "OVERWATCH_USAGE_RUN": "1"})
    said = json.loads(r.stdout)
    if said.get("is_error"):
        raise ValueError("/usage ended with an error")
    return parse(said.get("result") or "", datetime.now(timezone.utc))


def read_allowance():
    path = os.path.join(OUT, "readings.json")
    have = load(path, {})
    kept = [r for r in have.get("readings") or [] if r["at"] > stamp(datetime.now(timezone.utc) - timedelta(days=DAYS))]
    failed = None
    try:
        kept.append(reading())
    except Exception as e:  # /usage isn't made for scripts, so any update of Claude Code may change it
        failed = {"at": stamp(), "why": type(e).__name__ + (": " + str(e) if type(e) is ValueError else "")}
    save(path, {"version": VERSION, "readings": kept, "failed": failed})


# --- the transcripts


def under(path, folder):
    return path == folder or path.startswith(folder.rstrip("/") + "/")


def private(path):
    return any(under(path, p) or under(os.path.realpath(path), p) for p in PRIVATE)


class Folders:
    """Finds the folder that stands for a path. Remembered, because the same few thousand come up again and again."""

    def __init__(self):
        self.known = {}

    def of(self, path):
        """The path itself up to a few folders below the top of its repo; None outside one."""
        folder = path if os.path.isdir(path) else os.path.dirname(path)
        if folder not in self.known:
            self.known[folder] = self.find(folder)
        return self.known[folder]

    @staticmethod
    def find(folder):
        if under(folder, tempfile.gettempdir()) or under(folder, CLAUDE):
            return None
        if private(folder):
            return "private"
        top = folder
        while not os.path.exists(os.path.join(top, ".git")):
            if top == os.path.dirname(top):
                return None
            top = os.path.dirname(top)
        rest = os.path.relpath(folder, top).split(os.sep)
        return top if rest == ["."] else os.path.join(top, *rest[:DEPTH])


def paths(message, cwd):
    """The paths the tool calls of a message name."""
    for c in message.get("content") or []:
        given = c.get("input") if isinstance(c, dict) and c.get("type") == "tool_use" else None
        if not isinstance(given, dict):
            continue
        for k in ("file_path", "notebook_path", "path"):
            if isinstance(given.get(k), str):
                yield os.path.normpath(os.path.join(cwd, os.path.expanduser(given[k])))
        if isinstance(given.get("command"), str):
            text = re.sub(r"(?<![\w/])(~|\$HOME|\$\{HOME\})(?=/)", lambda _: HOME, given["command"][:20000])
            for word in re.findall(r"(?<![\w/.:$-])/?[\w.@+-]+(?:/[\w.@+-]+)+", text):
                path = os.path.normpath(os.path.join(cwd, word))
                if word.startswith("/") and under(path, HOME) or not word.startswith("/") and os.path.isdir(os.path.join(cwd, word.split("/")[0])):
                    yield path


def count(state, folders, r, where):
    """Add one request to the rows, once: a transcript repeats it for each part of its answer."""
    m = r.get("message") or {}
    u, sid, at = m.get("usage"), r.get("sessionId"), r.get("timestamp") or ""
    if not u or not sid or m.get("model") == "<synthetic>" or at < state["oldest"]:
        return
    chat = state["chats"].setdefault(sid, {})
    cwd = r.get("cwd") or HOME
    for path in paths(m, cwd):
        f = folders.of(path)
        if f:
            touched = where.setdefault("touched", list(chat.get("touched") or []))
            if f in touched:
                touched.remove(f)
            touched.append(f)
            del touched[:-TOUCHED]
            chat["touched"] = list(touched)
    touched = where.get("touched") or chat.get("touched") or []
    hidden = private(cwd) or touched[-1:] == ["private"]
    if hidden or "private" in touched:
        chat["private"] = True
    key = f"{m.get('id')} {r.get('requestId')}"
    if key in state["seen"]:
        return
    state["seen"][key] = at[:10]
    made = u.get("cache_creation") or {}
    write, hour = u.get("cache_creation_input_tokens") or 0, made.get("ephemeral_1h_input_tokens") or 0
    tokens = [1, u.get("input_tokens") or 0, max(0, write - hour), hour, u.get("cache_read_input_tokens") or 0, u.get("output_tokens") or 0]
    named = [] if hidden else [f for f in touched if f != "private"]
    row = json.dumps([at[11:13], sid, "" if hidden else cwd, named, m.get("model") or "", r.get("effort") or "", bool(r.get("isSidechain")), hidden])
    rows = state["days"].setdefault(at[:10], {})
    rows[row] = [a + b for a, b in zip(rows.get(row) or [0] * 6, tokens)]
    state["changed"].add(at[:10])
    if not r.get("isSidechain") and at >= chat.get("at", ""):
        chat.update(at=at, context=tokens[1] + write + tokens[4])


def read_transcript(state, folders, path):
    where = state["files"].setdefault(path, {"to": 0})
    size = os.path.getsize(path)
    if size < where["to"]:
        where["to"] = 0  # written anew; the requests already counted are known by their ids
    if size == where["to"]:
        return
    with open(path, "rb") as f:
        f.seek(where["to"])
        for line in f:
            if not line.endswith(b"\n"):
                break  # still being written
            where["to"] += len(line)
            titled = b'-title"' in line[:400]
            if not titled and b'"type":"assistant"' not in line:
                continue
            try:
                r = json.loads(line)
                if r.get("type") == "assistant":
                    count(state, folders, r, where)
                elif r.get("type") in ("ai-title", "custom-title") and r.get("sessionId"):
                    chat = state["chats"].setdefault(r["sessionId"], {})
                    chat[r["type"]] = r.get("customTitle") or r.get("aiTitle") or ""
            except (ValueError, TypeError, AttributeError, KeyError):
                continue  # a line of a kind this doesn't know


def read_transcripts():
    path = os.path.join(OWN, "state.json")
    state = load(path, {})
    if state.get("version") != VERSION or state.get("private") != PRIVATE:  # what is private changed, so count again
        state = {"version": VERSION, "private": PRIVATE, "files": {}, "seen": {}, "days": {}, "chats": {}}
    oldest = state["oldest"] = stamp(datetime.now(timezone.utc) - timedelta(days=DAYS))[:10]
    before, state["changed"], folders = set(state["days"]), set(), Folders()
    found = {}
    for f in glob.glob(os.path.join(CLAUDE, "projects", "**", "*.jsonl"), recursive=True):
        try:
            found[f] = os.path.getmtime(f)
        except OSError:
            pass
    for f in sorted(found, key=found.get):
        if found[f] > time.time() - DAYS * 86400:
            try:
                read_transcript(state, folders, f)
            except OSError:
                pass
    state["files"] = {f: v for f, v in state["files"].items() if f in found}
    state["seen"] = {k: d for k, d in state["seen"].items() if d >= oldest}
    state["days"] = {d: r for d, r in state["days"].items() if d >= oldest}
    state["chats"] = {s: c for s, c in state["chats"].items() if c.get("at", "9") >= oldest}
    changed = state.pop("changed")

    for day in state["days"]:
        if day in changed or not os.path.exists(os.path.join(OUT, day + ".json")):
            names = ("hour", "session", "folder", "touched", "model", "effort", "agent", "private")
            counts = ("requests", "input", "write_5m", "write_1h", "read", "output")
            rows = [{**dict(zip(names, json.loads(k))), **dict(zip(counts, v))} for k, v in sorted(state["days"][day].items())]
            save(os.path.join(OUT, day + ".json"), {"version": VERSION, "rows": rows})
    for day in before - set(state["days"]):
        try:
            os.remove(os.path.join(OUT, day + ".json"))
        except OSError:
            pass
    chats = {s: {"name": "" if c.get("private") else c.get("custom-title") or c.get("ai-title") or "", "private": bool(c.get("private")),
                 "at": c["at"], "context": c["context"]} for s, c in state["chats"].items() if "at" in c}
    save(os.path.join(OUT, "chats.json"), {"version": VERSION, "chats": chats})
    save(path, state)  # last: a run that stops before this is simply done again


def main():
    if not os.path.isdir(OUT):
        sys.exit(f"no {OUT} - make the folder to have usage collected")
    os.umask(0o077)
    os.makedirs(OWN, mode=0o700, exist_ok=True)
    with open(os.path.join(OWN, "lock"), "w") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except OSError:
            return  # another one is at it
        os.nice(10)
        read_transcripts()
        read_allowance()


if __name__ == "__main__":
    main()
