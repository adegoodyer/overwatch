package http

import (
	"html"
	"strings"
	"testing"
	"time"

	"github.com/adegoodyer/overwatch/internal/sessions"
	"github.com/adegoodyer/overwatch/internal/usage"
)

type used usage.Usage

func (u used) Current() usage.Usage { return usage.Usage(u) }

// aWeek is one that is half over with 60% used.
func aWeek() usage.Week {
	now := time.Now().UTC().Truncate(time.Hour)
	w := usage.Week{Start: now.Add(-84 * time.Hour), Resets: now.Add(84 * time.Hour), Used: 60, Left: 40, Readings: []usage.Reading{{At: now.Add(-60 * time.Hour), Used: 20}, {At: now, Used: 60}}}
	w.Parts = []usage.Part{
		{Kind: usage.Finished, Project: "example/ledger", Phase: "0", Title: "Start", Step: "0.1", Model: "claude-opus-5-6", Effort: "high", Share: 30},
		{Kind: usage.Finished, Project: "example/ledger", Phase: "0", Title: "Start", Step: "0.2", Model: "claude-sonnet-5-6", Share: 10},
		{Kind: usage.Since, Project: "example/ledger", Model: "claude-opus-5-6", Agent: true, Share: 8},
		{Kind: usage.Other, Model: "claude-opus-5-6", Share: 7},
		{Kind: usage.Elsewhere, Share: 5},
	}
	for _, k := range []string{"0.1", "0.2", "0.3", "0.4"} {
		w.Steps = append(w.Steps, usage.Step{Project: "example/ledger", Key: k, Phase: "0", At: now})
	}
	w.Chats = []usage.Chat{{ID: "a", Name: "Long one", Context: 412_000, Share: 40, Project: "example/ledger"}, {ID: "b", Name: "Ended", Context: 300_000, Share: 9}, {ID: "c", Private: true, Context: 1000, Share: 6}}
	return w
}

func words(body string) string {
	var out strings.Builder
	in := false
	for _, r := range body {
		switch {
		case r == '<':
			in = true
			out.WriteByte(' ')
		case r == '>':
			in = false
		case !in:
			out.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(html.UnescapeString(out.String())), " ")
}

func TestUsagePage(t *testing.T) {
	s := worktreeServer(t)
	s.opts.Usage = used{Weeks: []usage.Week{aWeek()}, Found: true}
	s.opts.Sessions = running{{ID: "a", State: sessions.Idle, Since: time.Now()}}
	body := get(t, s, "localhost:8686", "/usage").Body.String()
	contains(t, "the menu", body, `<a href="/usage" aria-current="page">`)
	text := words(body)
	contains(t, "the page", text, "4 steps finished with 60% of the week", "Phase 0 - Start of ledger: 40.0% of the week, or 10.0% a step",
		"Phase 0 - Start ledger 40.0% 4 10.0%", "Since the last step ledger 8.0% - -", "Other no project, or kept private 7.0%", "Elsewhere another device, on days with nothing here 5.0%", "All 60.0% 4",
		"40% left", "10 points over an even pace. At this rate it runs out about 28 hours before the reset.",
		"Opus 5.6 45.0% Sonnet 5.6 10.0%", "main chats 47.0% subagents 8.0%", "Long one start a fresh chat ledger 412k", "Ended 300k", "Private chat 1k",
		"Nothing to go on yet. A project is listed once 5 of its steps",                                                   // UAT 6.11: 4 aren't enough
		"The shares are estimates", "The allowance is your whole account's, while the breakdown covers this machine only") // UAT 6.16
	if strings.Contains(text, "week before") {
		t.Error("it compares with a week that isn't there")
	}
	contains(t, "by project", words(get(t, s, "localhost:8686", "/usage?by=project").Body.String()), "What each project cost", "ledger 48.0% 4 12.0%")
	contains(t, "by model", words(get(t, s, "localhost:8686", "/usage?by=model").Body.String()), "What each model cost", "Opus 5.6 45.0%", "Elsewhere another device")
}

// UAT 6.11: a project with 5 finished steps on record shows what its next phase is likely to use.
func TestWhatFits(t *testing.T) {
	s := worktreeServer(t)
	w := aWeek()
	w.Steps = append(w.Steps, usage.Step{Project: "example/ledger", Key: "0.5", Phase: "0", At: w.Start})
	s.opts.Usage = used{Weeks: []usage.Week{w}, Found: true}
	contains(t, "what fits", words(get(t, s, "localhost:8686", "/usage").Body.String()), "Phase 1 - A ledger, 1 step left 8.0% yes")
	w.Used, w.Left = 95, 5
	s.opts.Usage = used{Weeks: []usage.Week{w}, Found: true}
	contains(t, "what doesn't fit", words(get(t, s, "localhost:8686", "/usage").Body.String()), "Phase 1 - A ledger, 1 step left 8.0% after")
}

// UAT 6.13: a failed reading leaves the last one with its age, and the breakdown.
func TestUsageFailed(t *testing.T) {
	s := worktreeServer(t)
	s.opts.Usage = used{Weeks: []usage.Week{aWeek()}, Failed: &usage.Failed{At: time.Now(), Why: "no weekly figure"}, Found: true}
	body := get(t, s, "localhost:8686", "/usage").Body.String()
	contains(t, "a failed reading", body, "Last read <time data-since", `role="img"`)
	contains(t, "a failed reading", words(body), "Your allowance couldn't be read", "The collector says: no weekly figure", "Phase 0 - Start ledger 40.0%")
}

// UAT 6.10: the week before stays to compare with, and a week that has ended says so.
func TestUsageWeekBefore(t *testing.T) {
	s := worktreeServer(t)
	now, before := aWeek(), aWeek()
	before.Start, before.Resets = before.Start.AddDate(0, 0, -7), before.Resets.AddDate(0, 0, -7)
	before.Parts, before.Used = before.Parts[:2], 40
	before.Left = 60
	before.Parts[0].Share = 10
	s.opts.Usage = used{Weeks: []usage.Week{now, before}, Found: true}
	contains(t, "this week", words(get(t, s, "localhost:8686", "/usage").Body.String()), "The week before was 4 steps with 40%.", "Phase 0 - Start ledger 40.0% 4 10.0% +20.0")
	contains(t, "last week", words(get(t, s, "localhost:8686", "/usage?week="+weekKey(before)).Body.String()), "60% was left", "was left when the week ended", "Week after")
	s.opts.Usage = used{Weeks: []usage.Week{before}, Found: true}
	contains(t, "after the reset", words(get(t, s, "localhost:8686", "/usage").Body.String()), "The new one shows here after its first reading")
}

// UAT 6.15: without a folder there is no menu entry, and the page says how to set it up.
func TestUsageSetup(t *testing.T) {
	s := worktreeServer(t)
	body := get(t, s, "localhost:8686", "/usage").Body.String()
	contains(t, "without a folder", body, "OVERWATCH_USAGE_DIR", "mkdir -p -m 700")
	if strings.Contains(body, `href="/usage"`) {
		t.Error("the menu has Usage without a folder")
	}
	s.opts.Usage = used{}
	contains(t, "a folder that can't be read", get(t, s, "localhost:8686", "/usage").Body.String(), "can't read the folder")
}

// After an early reset the chart goes back up, the pace starts again and what was used before still counts.
func TestUsageEarlyReset(t *testing.T) {
	s := worktreeServer(t)
	w := aWeek()
	now := w.Readings[1].At
	w.Used, w.Left, w.Early = 90, 70, []time.Time{now.Add(-24 * time.Hour)}
	w.Readings = []usage.Reading{{At: now.Add(-25 * time.Hour), Used: 60}, {At: now.Add(-24 * time.Hour), Used: 2}, {At: now, Used: 30}}
	s.opts.Usage = used{Weeks: []usage.Week{w}, Found: true}
	contains(t, "an early reset", words(get(t, s, "localhost:8686", "/usage").Body.String()), "finished with 90% of a week's allowance", "70% left", "The allowance was reset early, first seen",
		"7.8 points over an even pace since the early reset. At this rate it runs out about 28 hours before the reset.")
}

func TestModelName(t *testing.T) {
	for in, want := range map[string]string{"claude-opus-5-6": "Opus 5.6", "claude-haiku-4-5-20251001": "Haiku 4.5", "claude-sonnet-5": "Sonnet 5", "other": "other", "": "not known", "claude-": "claude-"} {
		if got := modelName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
