package http

import (
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adegoodyer/overwatch/internal/board"
	"github.com/adegoodyer/overwatch/internal/statefile"
)

func kindsOf(list []waiting) string {
	var out []string
	for _, x := range list {
		name := x.Where
		if x.P != nil {
			name = x.P.Name
		}
		out = append(out, x.Kind+" "+name+": "+x.Title)
	}
	return strings.Join(out, "\n")
}

// UAT 4.40, 4.49: the home page has everything that only the reader can move forward, in the order the reader chose.
func TestWhatWaits(t *testing.T) {
	_, root := pagesServer(t)
	writeTo(t, filepath.Join(root, "apps/alerts/README.md"), "# alerts\n\nStatus: **building**\n")
	writeTo(t, filepath.Join(root, "apps/alerts/docs/01-specification.md"), "# Spec\n\n## Open Questions\n| # | Question | Answer |\n| - | - | - |\n| 1 | Who is paged? | |\n| 2 | By phone? | - |\n| 3 | Keep them for a year? | after v1.0 |\n| 4 | ~~Which tool?~~ | closed: ours |\n")
	writeTo(t, filepath.Join(root, "apps/alerts/docs/02-user-acceptance-tests.md"), "# UAT\n\n## 1 - Rules\n| ✓ | # | Criterion |\n| - | - | - |\n| ⬜ | 1.1 | It reads well |\n| ⬜ | 1.2 | A test says so `[A]` |\n| ✅ | 1.3 | Met |\n| ⬜ | 1.4 | Comes with phase 2 |\n| ⬜ | 1.5 | It is quick |\n")
	writeTo(t, filepath.Join(root, "apps/alerts/docs/03-roadmap.md"), "# Roadmap\n\n## Phase 1 - Rules\n| ✓ | # | Step | UAT | Needs |\n| - | - | - | - | - |\n| ✅ | 1.1 | rules | 1.1 - 1.5 | |\n\n## Phase 2 - Pages\n| ✓ | # | Step | UAT | Needs |\n| - | - | - | - | - |\n| ⬜ | 2.1 | **the number** - **you**: say whose | | 1.1 |\n| ⬜ | 2.2 | paging | 1.4 | 2.1 |\n| ⬜ | 2.3 | a rota | | 2.2 |\n")
	writeTo(t, filepath.Join(root, "apps/old/README.md"), "# old\n\nStatus: **retired**\n")
	writeTo(t, filepath.Join(root, "apps/old/docs/01-specification.md"), "# Spec\n\n## Open Questions\n- Does it matter?\n")
	s, _ := pagesServerAt(t, root)
	b := s.opts.Boards.Current()
	all, later := s.waiting(b, time.Now())
	got := kindsOf(all)
	want := "Check alerts: 1.1 It reads well\nDo alerts: 2.1 the number\nDecide alerts: Who is paged?" // the finished phase first
	if !strings.Contains(got, want) {
		t.Errorf("waiting:\n%s\nwant in it\n%s", got, want)
	}
	for _, w := range []string{"Check alerts: 1.1 It reads well", "Review ledger: The architecture"} {
		if !strings.Contains(got, w) {
			t.Errorf("%q is missing from\n%s", w, got)
		}
	}
	if strings.Contains(got, " old: ") {
		t.Error("a retired project has something waiting")
	}
	for _, x := range all {
		if x.P.Name == "alerts" && (x.Kind == do && x.Holds != 2 || x.Kind == decide && x.More != 1 || x.Kind == check && x.More != 1) {
			t.Errorf("%s: holds up %d, %d more", x.Kind, x.Holds, x.More)
		}
	}
	if got := kindsOf(later); !strings.Contains(got, "Keep them for a year?") || strings.Contains(got, "paged") {
		t.Errorf("put off:\n%s", got)
	}
	if err := s.opts.Stars.Set("example", "ledger", true); err != nil {
		t.Fatal(err)
	}
	all, _ = s.waiting(b, time.Now())
	if got := kindsOf(all); strings.Index(got, " ledger: ") > strings.Index(got, " alerts: ") {
		t.Errorf("a starred project isn't first:\n%s", got)
	}
	post := func(path, form string) int {
		r := httptest.NewRequest("POST", "http://localhost:8686"+path, strings.NewReader("csrf="+s.csrf+"&"+form))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "http://localhost:8686")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w.Code
	}
	starts := func(why, want string) {
		t.Helper()
		all, _ := s.waiting(b, time.Now())
		if got := kindsOf(all); !strings.HasPrefix(got, want) {
			t.Errorf("%s:\n%s\nwant it to start with %s", why, got, want)
		}
	}
	if a, b := post("/sort", "by=luck"), post("/sort", "by=unblock"); a != 400 || b != 303 {
		t.Errorf("choosing the order: %d for one there isn't, %d for one there is", a, b)
	}
	starts("what holds up the most", "Do alerts: 2.1")
	post("/sort", "by=kind")
	starts("by kind", "Do ")
	for _, x := range all {
		if x.Kind == check && x.P.Name == "alerts" {
			post("/pin", url.Values{"key": {x.Key}, "on": {"1"}}.Encode())
			starts("put first", "Check alerts: 1.1")
			post("/pin", url.Values{"key": {x.Key}, "on": {"0"}}.Encode())
			starts("put back", "Do ")
		}
	}
	home := get(t, s, "localhost:8686", "/").Body.String()
	contains(t, "home", home, "Waiting for you", "holds up 2 steps", "put off for later", "Since you last looked")
	if one := get(t, s, "localhost:8686", "/?kind=Review").Body.String(); !strings.Contains(one, "The architecture") || strings.Contains(one, "Who is paged?") {
		t.Error("the filter doesn't leave only what it names")
	}
}

// UAT 4.40: a worktree nobody has touched for a day waits too, and what is ticked in one no longer does.
func TestWorktreesThatWait(t *testing.T) {
	s := worktreeServer(t)
	b := s.opts.Boards.Current()
	now, _ := s.waiting(b, time.Now())
	if got := kindsOf(now); strings.Contains(got, "feature-certs") {
		t.Errorf("one just worked on waits:\n%s", got)
	}
	then, _ := s.waiting(b, time.Now().Add(25*time.Hour))
	if got := kindsOf(then); !strings.Contains(got, "Merge example: feature-certs") {
		t.Errorf("one left for a day doesn't wait:\n%s", got)
	}
	for _, c := range b.Checkouts { // as when its branch is merged
		if c.Name == "feature-certs" {
			c.Ahead = false
		}
	}
	for _, p := range b.Projects {
		p.Worktrees = nil
	}
	if gone, _ := s.waiting(b, time.Now().Add(25*time.Hour)); !strings.Contains(kindsOf(gone), "Tidy example: feature-certs") {
		t.Errorf("a merged one isn't to tidy:\n%s", kindsOf(gone))
	}
}

// UAT 4.48: what happened since the last visit is added up by project, each step once.
func TestNews(t *testing.T) {
	s := worktreeServer(t)
	now := time.Now()
	event := func(ago time.Duration, kind, project, checkout, text string) board.Event {
		return board.Event{Time: now.Add(-ago), Kind: kind, Repo: "example", Project: project, Checkout: checkout, Text: text}
	}
	path := filepath.Join(t.TempDir(), "activity.json")
	if err := statefile.Save(path, map[string]any{"days": 90, "events": []board.Event{
		event(time.Minute, "step-done", "ledger", "main", "step 1.1 done: a"),
		event(2*time.Minute, "criterion-ticked", "ledger", "main", "criterion 1.2 unticked: b"),
		event(3*time.Minute, "criterion-ticked", "ledger", "main", "criterion 1.2 ticked: b"),
		event(4*time.Minute, "criterion-ticked", "ledger", "main", "criterion 1.3 ticked: c"),
		event(5*time.Minute, "step-done", "ledger", "feature-certs", "step 1.1 done: a"),
		event(6*time.Minute, "doc-changed", "certs", "feature-certs", "README changed"),
		event(30*time.Hour, "step-done", "certs", "feature-certs", "step 9.9 done: long ago"),
	}}); err != nil {
		t.Fatal(err)
	}
	if err := s.opts.Boards.(*board.Live).Remember(path); err != nil {
		t.Fatal(err)
	}
	out, edited, _ := s.news(s.opts.Boards.Current(), now.Add(-time.Hour))
	if len(out) != 1 || len(out[0].Steps) != 1 || strings.Join(out[0].Said, ", ") != "1 criterion met" && strings.Join(out[0].Said, ", ") != "phase 1 finished, 1 criterion met" {
		t.Errorf("news: %+v", out)
	}
	if len(edited) != 1 || edited[0].Name != "certs" {
		t.Errorf("only edited: %v", edited)
	}
	contains(t, "the last day", get(t, s, "localhost:8686", "/").Body.String(), "1 step done", "Only wording changed in", "Mark as read")
	contains(t, "the last week", get(t, s, "localhost:8686", "/?since=week").Body.String(), "long ago")
	r := httptest.NewRequest("POST", "http://localhost:8686/read", strings.NewReader("csrf="+s.csrf))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "http://localhost:8686")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 303 {
		t.Errorf("mark as read: %d", w.Code)
	}
	if body := get(t, s, "localhost:8686", "/").Body.String(); strings.Contains(body, "1 step done") || !strings.Contains(body, "No step or decision moved") {
		t.Error("news marked as read is still there")
	}
}

// The menu says how much waits, but not to someone who hasn't signed in.
func TestMenuCounts(t *testing.T) {
	_, root := pagesServer(t)
	writeTo(t, filepath.Join(root, "apps/alerts/README.md"), "# alerts\n\nStatus: **building**\n")
	writeTo(t, filepath.Join(root, "apps/alerts/docs/01-specification.md"), "# Spec\n\n## Open Questions\n- Who is paged?\n")
	s, _ := pagesServerAt(t, root)
	all, _ := s.waiting(s.opts.Boards.Current(), time.Now())
	if p := s.page("Settings"); len(all) == 0 || p.Waits != len(all) {
		t.Errorf("the menu says %d wait and the home page has %d", p.Waits, len(all))
	}
	if p := s.bare("Sign in"); p.Waits != 0 || p.Asks != 0 {
		t.Errorf("the sign-in page says %d and %d wait", p.Waits, p.Asks)
	}
}
