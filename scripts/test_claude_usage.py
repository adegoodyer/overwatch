"""python3 -m unittest discover scripts - the collector of usage run on made-up transcripts, with a made-up claude."""
import importlib.util
import json
import os
import subprocess
import sys
import tempfile
import time
import unittest
from datetime import datetime, timedelta, timezone

PLUGIN = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "plugin")
SAID = "Current session: 17% used · resets {session}\nCurrent week (all models): 80% used · resets {week}\nCurrent week (Fable): 0% used\n\nLast 24h"
NOW = datetime.now(timezone.utc)
DAY = NOW.strftime("%Y-%m-%d")
WORDS = "words nobody else may see"


def collector():
    spec = importlib.util.spec_from_file_location("claude_usage", os.path.join(PLUGIN, "claude-usage.py"))
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    return m


class Usage(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.home = os.path.realpath(self.tmp.name)
        self.out = self.home + "/state/usage"
        self.src = self.home + "/src"
        for d in ("state/usage", "tmp", "bin", ".claude/projects/one", ".claude/sessions", "work/client", "src/shop/apps/ledger/docs", "src/shop/apps/search", "src/shop/.git"):
            os.makedirs(os.path.join(self.home, d))
        self.n = 0
        self.says(SAID.format(session="8:40pm (Europe/London)", week="Dec 29, 5am (Europe/London)"))

    def tearDown(self):
        self.tmp.cleanup()

    def says(self, text, code=0):
        """A claude that answers with text, and notes how it was called."""
        with open(self.home + "/bin/claude", "w") as f:
            f.write(f"#!{sys.executable}\nimport json, os, sys\n"
                    f"open({self.home + '/called'!r}, 'a').write(os.environ.get('OVERWATCH_USAGE_RUN', '') + ' '.join(sys.argv[1:]) + '\\n')\n"
                    f"print(json.dumps({{'is_error': False, 'result': {text!r}}}))\nsys.exit({code})\n")
        os.chmod(self.home + "/bin/claude", 0o755)

    def request(self, sid="one", cwd=None, tool=None, mid=None, at=None, **more):
        self.n += 1
        content = [{"type": "text", "text": WORDS}] + ([{"type": "tool_use", "name": "x", "input": tool}] if tool else [])
        return {"type": "assistant", "sessionId": sid, "requestId": "r" + (mid or str(self.n)), "cwd": cwd or self.src + "/shop/apps/ledger", "effort": "high",
                "timestamp": (at or NOW).strftime("%Y-%m-%dT%H:%M:%S.000Z"), "isSidechain": False,
                "message": {"id": "m" + (mid or str(self.n)), "model": "claude-opus-5-6", "content": content, "usage": {
                    "input_tokens": 2, "output_tokens": 30, "cache_read_input_tokens": 1000, "cache_creation_input_tokens": 500,
                    "cache_creation": {"ephemeral_1h_input_tokens": 400, "ephemeral_5m_input_tokens": 100}}}, **more}

    def write(self, *lines, name="one/one.jsonl", mode="a"):
        with open(self.home + "/.claude/projects/" + name, mode) as f:
            for l in lines:
                f.write(l if isinstance(l, str) else json.dumps(l, separators=(",", ":")) + "\n")

    def env(self, **more):
        return {"HOME": self.home, "PATH": self.home + "/bin:" + os.environ["PATH"], "TMPDIR": self.home + "/tmp",
                "OVERWATCH_USAGE_DIR": self.out, "OVERWATCH_USAGE_PRIVATE": "~/work", **more}

    def collect(self, **env):
        r = subprocess.run([sys.executable, PLUGIN + "/claude-usage.py"], env=self.env(**env), capture_output=True, text=True, timeout=20)
        self.assertEqual((r.returncode, r.stdout, r.stderr), (0, "", ""))

    def read(self, name):
        with open(os.path.join(self.out, name)) as f:
            return json.load(f)

    def rows(self, day=DAY):
        return self.read(day + ".json")["rows"]

    def test_the_allowance(self):  # UAT 6.1
        self.collect()
        self.collect()
        got = self.read("readings.json")
        self.assertEqual([(r["week"], r["session"]) for r in got["readings"]], [(80, 17)] * 2)
        self.assertIsNone(got["failed"])
        self.assertTrue(got["readings"][0]["week_resets"].endswith("-12-29T05:00:00Z"))
        with open(self.home + "/called") as f:
            self.assertEqual(f.read(), "1-p /usage --output-format json --no-session-persistence\n" * 2)

    def test_an_answer_it_cannot_read_keeps_the_last_one(self):  # UAT 6.13
        self.collect()
        self.write(self.request())
        self.says("Usage has a new look")
        self.collect()
        got = self.read("readings.json")
        self.assertEqual(len(got["readings"]), 1)
        self.assertIn("no weekly figure", got["failed"]["why"])
        self.assertEqual(len(self.rows()), 1)

    def test_when_the_week_resets(self):
        m = collector()
        at = lambda text, *now: m.resets(text, datetime(*now, tzinfo=timezone.utc))
        self.assertEqual(at("Dec 29, 5am (Europe/London)", 2026, 12, 27, 20), "2026-12-29T05:00:00Z")
        self.assertEqual(at("Jan 2, 12am (Europe/London)", 2026, 12, 30), "2027-01-02T00:00:00Z")
        self.assertEqual(at("Jul 7, 5:30am (Europe/London)", 2026, 7, 5), "2026-07-07T04:30:00Z")
        self.assertEqual(at("12:10pm (America/New_York)", 2026, 12, 27, 18), "2026-12-28T17:10:00Z")
        self.assertIsNone(at("soon", 2026, 12, 27))
        self.assertIsNone(m.parse("Current week (all models): 0% used", NOW)["week_resets"])

    def test_a_request_counts_once(self):  # UAT 6.5
        r = self.request(mid="same")
        self.write(r, r)
        self.write(r, name="one/copy.jsonl")
        self.collect()
        self.write(r)
        self.collect()
        row, = self.rows()
        self.assertEqual({k: row[k] for k in ("requests", "input", "write_5m", "write_1h", "read", "output")},
                         {"requests": 1, "input": 2, "write_5m": 100, "write_1h": 400, "read": 1000, "output": 30})
        self.assertEqual((row["hour"], row["model"], row["effort"], row["agent"]), (NOW.strftime("%H"), "claude-opus-5-6", "high", False))

    def test_only_what_is_new_is_read_and_half_a_line_waits(self):
        whole = json.dumps(self.request(), separators=(",", ":")) + "\n"
        self.write(self.request(), whole[:200])
        self.collect()
        self.assertEqual(self.rows()[0]["requests"], 1)
        self.write(whole[200:])
        self.collect()
        self.assertEqual(self.rows()[0]["requests"], 2)
        self.write(self.request(), mode="w")  # written anew and shorter
        self.collect()
        self.assertEqual(self.rows()[0]["requests"], 3)

    def test_which_folders(self):
        top = self.src
        self.write(self.request(cwd=top, tool={"file_path": self.src + "/shop/apps/ledger/docs/plan.md"}),
                   self.request(cwd=top, tool={"command": "cat shop/apps/search/a.go /etc/hosts https://x.example/a/b"}),
                   self.request(cwd=top, tool={"command": "ls ~/src/shop/apps/ledger"}),
                   self.request(cwd=top))
        self.collect()
        ledger, search = self.src + "/shop/apps/ledger", self.src + "/shop/apps/search"
        rows = {tuple(r["touched"]): r["requests"] for r in self.rows()}
        self.assertEqual(rows, {(ledger + "/docs",): 1, (ledger + "/docs", search): 1, (ledger + "/docs", search, ledger): 2})

    def test_a_subagent_starts_from_what_its_session_touched(self):
        os.makedirs(self.home + "/.claude/projects/one/one/subagents")
        self.write(self.request(cwd=self.src, tool={"file_path": self.src + "/shop/apps/search/a.go"}))
        self.collect()
        self.write(self.request(cwd=self.src, isSidechain=True), name="one/one/subagents/agent-a.jsonl")
        self.collect()
        self.assertEqual([(r["agent"], r["touched"]) for r in self.rows()], [(False, [self.src + "/shop/apps/search"]), (True, [self.src + "/shop/apps/search"])])

    def test_names_and_context(self):
        self.write({"type": "ai-title", "aiTitle": "Fix the import", "sessionId": "one"}, self.request(), self.request(isSidechain=True))
        self.collect()
        self.assertEqual(self.read("chats.json")["chats"], {"one": {"name": "Fix the import", "private": False, "at": self.read("chats.json")["chats"]["one"]["at"], "context": 1502}})
        self.write({"type": "custom-title", "customTitle": "The import", "sessionId": "one"}, {"type": "ai-title", "aiTitle": "Later", "sessionId": "one"})
        self.collect()
        self.assertEqual(self.read("chats.json")["chats"]["one"]["name"], "The import")

    def everything(self):
        text = ""
        for n in os.listdir(self.out):
            with open(os.path.join(self.out, n)) as f:
                text += n + f.read()
        return text

    def test_no_words_of_a_conversation_leave(self):  # UAT 6.2
        self.write(self.request(tool={"command": "echo " + WORDS}), {"type": "user", "sessionId": "one", "message": {"content": WORDS}})
        self.collect()
        self.assertNotIn(WORDS, self.everything())
        with open(self.out + "-collector/state.json") as f:
            self.assertNotIn(WORDS, f.read())

    def test_private_folders_have_no_names(self):  # UAT 6.3
        self.write({"type": "ai-title", "aiTitle": "Client invoice", "sessionId": "one"}, self.request(cwd=self.home + "/work/client"),
                   {"type": "ai-title", "aiTitle": "Client import", "sessionId": "two"}, self.request("two"),
                   self.request("two", tool={"command": f"ls {self.home}/work/client"}))
        self.collect()
        text = self.everything()
        for word in ("Client", "/work", "client"):
            self.assertNotIn(word, text)
        self.assertEqual(sum(r["requests"] for r in self.rows() if r["private"]), 2)
        self.assertEqual(sum(r["requests"] for r in self.rows()), 3)

    def test_a_folder_made_private_later_loses_its_name(self):
        self.write(self.request(cwd=self.home + "/work/client"))
        self.collect(OVERWATCH_USAGE_PRIVATE="")
        self.assertIn("/work/client", self.everything())
        self.collect()
        self.assertNotIn("client", self.everything())
        self.assertEqual(self.rows()[0]["requests"], 1)

    def test_a_deleted_transcript_stays_counted_and_old_days_go(self):  # UAT 6.14
        old = NOW - timedelta(days=34)
        self.write(self.request(), self.request(at=old), self.request(at=NOW - timedelta(days=60)))
        self.collect()
        self.assertEqual(self.rows(old.strftime("%Y-%m-%d"))[0]["requests"], 1)
        os.remove(self.home + "/.claude/projects/one/one.jsonl")
        self.collect()
        self.assertEqual(self.rows()[0]["requests"], 1)
        with open(self.out + "-collector/state.json") as f:
            state = json.load(f)
        gone = (NOW - timedelta(days=40)).strftime("%Y-%m-%d")
        state["days"][gone] = state["days"].pop(old.strftime("%Y-%m-%d"))
        with open(self.out + "-collector/state.json", "w") as f:
            json.dump(state, f)
        os.rename(self.out + "/" + old.strftime("%Y-%m-%d") + ".json", self.out + "/" + gone + ".json")
        self.collect()
        self.assertFalse(os.path.exists(self.out + "/" + gone + ".json"))

    def hook(self, event="Stop", **env):
        r = subprocess.run([sys.executable, PLUGIN + "/claude-sessions.py"], input=json.dumps({"hook_event_name": event, "session_id": "one", "cwd": self.src}), text=True,
                           capture_output=True, env=self.env(OVERWATCH_SESSIONS_DIR=self.home + "/sessions", **env), timeout=10)
        self.assertEqual((r.returncode, r.stdout, r.stderr), (0, "", ""))

    def runs(self, wait=5):
        until = time.time() + wait
        while time.time() < until and not os.path.exists(self.out + "/readings.json"):
            time.sleep(0.05)
        try:
            with open(self.home + "/called") as f:
                return len(f.readlines())
        except OSError:
            return 0

    def test_the_hook_starts_it_at_most_every_15_minutes(self):  # UAT 6.1
        self.hook("UserPromptSubmit")
        self.assertEqual(self.runs(0.5), 0)
        self.hook()
        self.assertEqual(self.runs(), 1)
        self.hook()
        time.sleep(0.5)
        self.assertEqual(self.runs(), 1)
        os.remove(self.out + "/readings.json")
        os.utime(self.out + "-collector/started", (time.time() - 1000,) * 2)
        self.hook()
        self.assertEqual(self.runs(), 2)

    def test_its_own_run_starts_nothing_and_is_not_listed(self):  # UAT 6.4
        self.hook(OVERWATCH_USAGE_RUN="1")
        self.assertEqual(self.runs(0.5), 0)
        self.assertFalse(os.path.exists(self.home + "/sessions/one.json"))

    def test_another_chat_does_not_list_its_run(self):  # UAT 6.4: each hook adds the running sessions it finds
        os.makedirs(self.out + "-collector")
        for sid, cwd in (("collecting", self.out + "-collector"), ("three", self.src)):
            with open(f"{self.home}/.claude/sessions/{sid}.json", "w") as f:
                json.dump({"pid": os.getpid(), "sessionId": sid, "name": sid, "cwd": cwd, "kind": "interactive", "status": "busy"}, f)
        self.hook("PostToolUse")
        self.assertEqual(os.listdir(self.home + "/sessions"), ["three.json"])

    def test_without_its_folder_the_hook_leaves_it_alone(self):
        os.rmdir(self.out)
        self.hook()
        self.assertEqual(self.runs(0.5), 0)
        self.assertFalse(os.path.exists(self.out + "-collector"))


if __name__ == "__main__":
    unittest.main()
