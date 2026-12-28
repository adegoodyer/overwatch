package usage

import (
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/adegoodyer/overwatch/internal/board"
	"github.com/adegoodyer/overwatch/internal/docs"
	"github.com/adegoodyer/overwatch/internal/repos"
)

// The week of these tests runs from Tuesday 5 January 2027 at 05:00 to the 12th.
var start = time.Date(2027, 1, 5, 5, 0, 0, 0, time.UTC)

func at(days, hours int) time.Time {
	return start.AddDate(0, 0, days).Add(time.Duration(hours) * time.Hour)
}

type world struct {
	t      *testing.T
	dir    string
	state  string
	b      *board.Board
	events []board.Event
	now    time.Time
	log    strings.Builder

	readings []map[string]any
	days     map[string][]map[string]any
	chats    map[string]any
}

func (w *world) Current() *board.Board { return w.b }
func (w *world) Events() []board.Event { return w.events }

func newWorld(t *testing.T) *world {
	w := &world{t: t, dir: t.TempDir(), state: filepath.Join(t.TempDir(), "usage.json"), now: at(3, 0), days: map[string][]map[string]any{}, chats: map[string]any{}}
	w.b = &board.Board{Checkouts: []*repos.Checkout{
		{Repo: "example", Kind: repos.Main, Path: "/src/example"},
		{Repo: "example", Kind: repos.Worktree, Name: "feature-x", Path: "/src/example/.worktrees/feature-x"},
	}}
	for _, name := range []string{"ledger", "search"} {
		v := &board.View{Checkout: board.MainCheckout, Dir: "apps/" + name}
		v.Roadmap.Phases = []docs.Phase{
			{ID: "1", Title: "Build", Steps: []docs.Step{{ID: "1.1", Text: "first"}, {ID: "1.2", Text: "second"}}},
			{ID: "2", Title: "Run", Steps: []docs.Step{{ID: "2.1", Text: "third"}}},
		}
		v.Summary.StepsTotal = 3
		w.b.Projects = append(w.b.Projects, &board.Project{ID: "example/" + name, Repo: "example", Name: name, Main: v})
	}
	return w
}

// tick marks a step done, and says so in the activity as a running Overwatch would.
func (w *world) tick(project, step string, when time.Time, done bool) {
	old := *w.b
	w.b = &old
	for _, p := range w.b.Projects {
		for _, ph := range p.Main.Roadmap.Phases {
			for i, s := range ph.Steps {
				if p.Name == project && s.ID == step {
					ph.Steps[i].Done = done
					word := map[bool]string{true: "done", false: "reopened"}[done]
					w.events = append([]board.Event{{Time: when, Kind: "step-done", Repo: "example", Project: project, Text: "step " + step + " " + word + ": " + s.Text}}, w.events...)
				}
			}
		}
	}
}

func (w *world) read(when time.Time, used any, resets any) {
	w.readings = append(w.readings, map[string]any{"at": when, "week": used, "week_resets": resets})
}

// use adds a million tokens of output, or as many as it says, for a chat.
func (w *world) use(when time.Time, chat, folder string, millions float64, more map[string]any) {
	r := map[string]any{"hour": when.Format("15"), "session": chat, "folder": folder, "model": "claude-opus-5-6", "effort": "high", "requests": 1, "output": int(millions * 1e6)}
	for k, v := range more {
		r[k] = v
	}
	d := when.Format(time.DateOnly)
	w.days[d] = append(w.days[d], r)
}

func (w *world) write() {
	w.t.Helper()
	put := func(name string, v any) {
		b, err := json.Marshal(v)
		if err == nil {
			err = os.WriteFile(filepath.Join(w.dir, name), b, 0o600)
		}
		if err != nil {
			w.t.Fatal(err)
		}
	}
	put("readings.json", map[string]any{"version": 1, "readings": w.readings, "failed": nil})
	put("chats.json", map[string]any{"version": 1, "chats": w.chats})
	for d, rows := range w.days {
		put(d+".json", map[string]any{"version": 1, "rows": rows})
	}
}

func (w *world) reader() *Reader {
	w.t.Helper()
	r := New(w.dir, w, slog.New(slog.NewTextHandler(io.MultiWriter(&w.log), nil)), func() {})
	r.now = func() time.Time { return w.now }
	if err := r.Remember(w.state); err != nil {
		w.t.Fatal(err)
	}
	return r
}

func (w *world) work() Usage {
	w.t.Helper()
	w.write()
	r := w.reader()
	r.look()
	return r.Current()
}

// sums adds up the shares by whatever name says.
func sums(w Week, name func(Part) string) map[string]float64 {
	out := map[string]float64{}
	for _, p := range w.Parts {
		out[name(p)] += p.Share
	}
	return out
}

func byStep(p Part) string { return strings.TrimSpace(p.Kind + " " + p.Project + " " + p.Step) }

func wants(t *testing.T, what string, got, want map[string]float64) {
	t.Helper()
	ok := len(got) == len(want)
	for k, v := range want {
		ok = ok && math.Abs(got[k]-v) < 1e-6
	}
	if !ok {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

// UAT 6.7: whatever the page groups by, the rows add up to the share of the week used.
func TestSharesAddUp(t *testing.T) {
	w := newWorld(t)
	w.read(at(0, 2), 4.0, at(7, 0))
	w.read(at(0, 9), 10.0, at(7, 0))
	w.read(at(1, 2), 13.0, at(7, 0)) // nothing ran here that day
	w.read(at(2, 2), 33.0, at(7, 0))
	w.use(at(0, 1), "a", "/src/example/apps/ledger", 3, nil)
	w.use(at(0, 1), "b", "/src/example/apps/search", 1, map[string]any{"model": "claude-sonnet-5-6", "output": 2_000_000, "agent": true})
	w.use(at(0, 3), "c", "/elsewhere", 1, nil)
	w.use(at(2, 1), "a", "/src/example/apps/ledger", 1, map[string]any{"private": true})
	w.use(at(2, 5), "a", "/src/example/apps/search", 1, nil) // after the day's last reading
	w.tick("ledger", "1.1", at(0, 4), true)
	u := w.work()
	if len(u.Weeks) != 1 || u.Weeks[0].Used != 33 || !u.Weeks[0].Start.Equal(start) {
		t.Fatalf("got %+v", u.Weeks)
	}
	got := u.Weeks[0]
	wants(t, "by step", sums(got, byStep), map[string]float64{"step example/ledger 1.1": 6, "since example/search": 2 + 10, "other": 2 + 10, "elsewhere": 3})
	wants(t, "by model", sums(got, func(p Part) string { return p.Model }), map[string]float64{"claude-opus-5-6": 28, "claude-sonnet-5-6": 2, "": 3})
	wants(t, "by agent", sums(got, func(p Part) string { return map[bool]string{true: "agent", false: "main"}[p.Agent] }), map[string]float64{"agent": 2, "main": 31})
	if len(got.Steps) != 1 || got.Steps[0].Title != "Build" || got.Steps[0].Label != "1.1" {
		t.Errorf("steps: got %+v", got.Steps)
	}
	if got.Chats[0].ID != "a" || math.Abs(got.Chats[0].Share-26) > 1e-6 {
		t.Errorf("chats: got %+v", got.Chats)
	}
}

// UAT 6.8: usage waits for the next step of its project, and for 7 days at most.
func TestUsageGoesToTheNextStep(t *testing.T) {
	w := newWorld(t)
	w.read(at(0, 10), 10.0, at(7, 0))
	w.use(at(0, 1), "a", "/src/example/apps/ledger", 1, nil)
	w.use(at(0, 5), "a", "/src/example/apps/ledger", 1, nil)
	w.write()
	r := w.reader()
	check := func(what string, want map[string]float64) {
		t.Helper()
		r.look()
		wants(t, what, sums(r.Current().Weeks[0], byStep), want)
	}
	check("nothing ticked", map[string]float64{"since example/ledger": 10})
	w.tick("ledger", "1.1", at(0, 3), true)
	check("a step", map[string]float64{"step example/ledger 1.1": 5, "since example/ledger": 5})
	w.tick("ledger", "1.2", at(1, 0), true)
	w.tick("ledger", "2.1", at(1, 0).Add(time.Minute), true)
	check("two at once", map[string]float64{"step example/ledger 1.1": 5, "step example/ledger 1.2": 2.5, "step example/ledger 2.1": 2.5})
	w.tick("ledger", "1.1", at(1, 1), false)
	check("one reopened", map[string]float64{"step example/ledger 1.2": 5, "step example/ledger 2.1": 5})
	w.tick("ledger", "1.1", at(2, 0), true)
	w.tick("ledger", "1.2", at(2, 0), false)
	w.tick("ledger", "2.1", at(2, 0), false)
	check("done again", map[string]float64{"step example/ledger 1.1": 10})
	w.tick("ledger", "1.1", at(2, 1), false)
	w.now = at(8, 0)
	check("no step for 7 days", map[string]float64{"none example/ledger": 10})
	w.tick("ledger", "1.1", at(7, 20), true)
	check("a step too late", map[string]float64{"none example/ledger": 10})
}

// A step ticked while Overwatch wasn't running has only its date, and one set aside isn't finished.
func TestStepsWithoutAnEvent(t *testing.T) {
	w := newWorld(t)
	steps := w.b.Projects[0].Main.Roadmap.Phases[0].Steps
	steps[0].Done, steps[0].Date = true, "2027-01-06"
	steps[1].Done, steps[1].Skipped, steps[1].Date = true, true, "2027-01-06"
	w.b.Projects[0].Main.Roadmap.Phases[1].Steps[0].Done = true // undated: nobody can say when
	got := finished(nil, w.b, nil, w.now)
	if len(got) != 1 || got[0].Key != "1.1" || got[0].At.In(time.Local).Format(time.DateTime) != "2027-01-06 23:59:59" {
		t.Errorf("got %+v", got)
	}
	w.b.Projects[0].Main.Roadmap.Phases = nil // caught half-written, or deleted
	if again := finished(got, w.b, nil, w.now); !reflect.DeepEqual(again, got) {
		t.Errorf("without its roadmap: got %+v", again)
	}
}

// UAT 6.10: weeks run from reset to reset and the one before stays.
func TestWeeksStartAtTheReset(t *testing.T) {
	w := newWorld(t)
	w.now = at(7, 9)
	w.read(at(6, 22), 80.0, at(7, 0).Add(20*time.Second))
	w.read(at(6, 23), 81.0, nil)
	w.read(at(7, 1), 2.0, at(14, 0))
	w.read(at(7, 2), nil, nil)
	w.use(at(6, 23), "a", "/src/example/apps/ledger", 1, nil) // 04:00, the day of the reset
	w.use(at(7, 0), "a", "/src/example/apps/search", 1, nil)  // 05:00
	u := w.work()
	if len(u.Weeks) != 2 {
		t.Fatalf("got %+v", u.Weeks)
	}
	wants(t, "this week", sums(u.Weeks[0], byStep), map[string]float64{"since example/search": 2})
	wants(t, "last week", sums(u.Weeks[1], byStep), map[string]float64{"since example/ledger": 81})
}

// An early reset fills the allowance again. The reset date may stay or move, and what was used before counts either way.
func TestEarlyReset(t *testing.T) {
	w := newWorld(t)
	w.read(at(0, 10), 60.0, at(7, 0))
	w.read(at(1, 2), 59.0, at(7, 0)) // rounded down, not a reset
	w.read(at(1, 3), 5.0, at(7, 0))
	w.read(at(2, 3), 25.0, at(7, 0))
	w.use(at(0, 1), "a", "/src/example/apps/ledger", 1, nil)
	w.use(at(1, 2), "a", "/src/example/apps/search", 1, nil)
	w.use(at(2, 1), "a", "/src/example/apps/ledger", 1, nil)
	u := w.work()
	if len(u.Weeks) != 1 || u.Weeks[0].Used != 85 || u.Weeks[0].Left != 75 || len(u.Weeks[0].Early) != 1 || !u.Weeks[0].Early[0].Equal(at(1, 3)) {
		t.Fatalf("the date stays: got %+v", u.Weeks)
	}
	wants(t, "the date stays", sums(u.Weeks[0], byStep), map[string]float64{"since example/ledger": 80, "since example/search": 5})

	w = newWorld(t) // only one model's usage was given back
	w.read(at(0, 10), 60.0, at(7, 0))
	w.read(at(1, 3), 40.0, at(7, 0))
	w.read(at(2, 3), 50.0, at(7, 0))
	if u = w.work(); u.Weeks[0].Used != 70 || u.Weeks[0].Left != 50 {
		t.Errorf("a reset in part: got %+v", u.Weeks[0])
	}

	w = newWorld(t)
	w.read(at(0, 10), 60.0, at(7, 0))
	w.read(at(1, 3), 5.0, at(8, 2))
	w.read(at(2, 3), 25.0, at(8, 2))
	w.use(at(0, 1), "a", "/src/example/apps/ledger", 1, nil)
	w.use(at(2, 1), "a", "/src/example/apps/search", 1, nil)
	for _, what := range []string{"the date moves", "after a restart"} {
		u = w.work()
		if len(u.Weeks) != 2 || u.Weeks[0].Used != 25 || u.Weeks[1].Used != 60 || !u.Weeks[1].Resets.Equal(u.Weeks[0].Start) {
			t.Fatalf("%s: got %+v", what, u.Weeks)
		}
	}
}

// UAT 6.14: saved weeks outlive the collector's files.
func TestSavedWeeksStay(t *testing.T) {
	w := newWorld(t)
	w.read(at(0, 10), 10.0, at(7, 0))
	w.read(at(1, 10), 20.0, at(7, 0))
	w.use(at(0, 1), "a", "/src/example/apps/ledger", 1, nil)
	w.use(at(1, 1), "a", "/src/example/apps/search", 1, nil)
	w.tick("ledger", "1.1", at(0, 4), true)
	before := w.work().Weeks[0]
	want := map[string]float64{"step example/ledger 1.1": 10, "since example/search": 10}
	wants(t, "before", sums(before, byStep), want)

	r := w.reader()
	r.look()
	if got := r.Current().Weeks[0]; !reflect.DeepEqual(got.Parts, before.Parts) || !reflect.DeepEqual(got.Chats, before.Chats) {
		t.Errorf("after a restart: got %+v", got)
	}
	w.now = at(9, 0)
	if err := os.Remove(filepath.Join(w.dir, at(0, 0).Format(time.DateOnly)+".json")); err != nil {
		t.Fatal(err)
	}
	delete(w.days, at(0, 0).Format(time.DateOnly))
	wants(t, "with a day gone", sums(w.work().Weeks[0], byStep), want)
	w.readings, w.days = nil, nil
	w.now = at(40, 0)
	wants(t, "with all of it gone", sums(w.work().Weeks[0], byStep), want)
	if err := os.RemoveAll(w.dir); err != nil {
		t.Fatal(err)
	}
	r = w.reader()
	r.look()
	if u := r.Current(); u.Found || len(u.Weeks) != 1 {
		t.Errorf("without the folder: got %+v", u)
	}
}

// The folder comes first, then the files the chat touched last, and a removed worktree is still known.
func TestProjects(t *testing.T) {
	w := newWorld(t)
	folders := map[string]string{"/src/example/.worktrees/feature-old": "example/search"}
	for _, c := range []struct {
		folder  string
		touched []string
		want    string
	}{
		{"/src/example/apps/ledger/src", []string{"/src/example/apps/search"}, "example/ledger"},
		{"/src/example", []string{"/src/example/apps/ledger", "/src/example/apps/search", "/tmp"}, "example/search"},
		{"/src/example/.worktrees/feature-x/apps/ledger", nil, "example/ledger"},
		{"/src/example/.worktrees/feature-gone/apps/ledger/src", nil, "example/ledger"},
		{"/src/example/.worktrees/feature-old", nil, "example/search"},
		{"/src/example/.worktrees/feature-gone", nil, ""},
		{"/src/other/apps/ledger", nil, ""},
		{"", nil, ""},
	} {
		if got := projectOf(w.b, rawRow{Folder: c.folder, Touched: c.touched}, map[string]string{}, folders); got != c.want {
			t.Errorf("%s with %v: got %q, want %q", c.folder, c.touched, got, c.want)
		}
	}
}

// UAT 6.3: what the collector marks private is in Other, without a name, in what is shown, saved and logged.
func TestPrivate(t *testing.T) {
	w := newWorld(t)
	w.read(at(0, 10), 10.0, at(7, 0))
	w.use(at(0, 1), "a", "/src/example/apps/ledger/hush", 1, map[string]any{"private": true})
	w.chats["a"] = map[string]any{"name": "hush", "private": true, "context": 5}
	u := w.work()
	wants(t, "private", sums(u.Weeks[0], byStep), map[string]float64{"other": 10})
	shown, _ := json.Marshal(u)
	kept, err := os.ReadFile(w.state)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(shown)+string(kept)+w.log.String(), "hush") {
		t.Errorf("a private name got out: %s", shown)
	}
}

// A file caught half-written changes nothing, and is read once it is whole.
func TestHalfWritten(t *testing.T) {
	w := newWorld(t)
	w.read(at(0, 10), 10.0, at(7, 0))
	w.use(at(0, 1), "a", "/src/example/apps/ledger", 1, nil)
	w.write()
	r := w.reader()
	r.look()
	before := r.Current()
	if err := os.WriteFile(filepath.Join(w.dir, "readings.json"), []byte(`{"readings":[`), 0o600); err != nil {
		t.Fatal(err)
	}
	if r.look() || !reflect.DeepEqual(r.Current(), before) {
		t.Errorf("half a file: got %+v", r.Current())
	}
	w.read(at(0, 11), 12.0, at(7, 0))
	w.write()
	if !r.look() || r.Current().Weeks[0].Used != 12 {
		t.Errorf("whole again: got %+v", r.Current())
	}
	if r.look() {
		t.Error("nothing changed, but a look says so")
	}
}

func TestPrices(t *testing.T) {
	for model, want := range map[string]float64{
		"claude-opus-5-6": 20, "claude-opus-5-6-20261101": 20, "claude-opus-5": 25, "claude-opus-5-9": 20, "claude-opus-4-20250514": 75, "claude-opus-4-7": 25,
		"claude-haiku-4-5-20251001": 5, "claude-haiku-7": 0.50, "claude-sonnet-4-6": 15, "claude-fable-5-1[1m]": 50, "something-else": 20,
	} {
		if got := priceOf(model).out; got != want {
			t.Errorf("%s: got %v, want %v", model, got, want)
		}
	}
}
