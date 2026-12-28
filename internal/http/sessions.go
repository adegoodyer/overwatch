package http

import (
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/adegoodyer/overwatch/internal/board"
	"github.com/adegoodyer/overwatch/internal/docs"
	"github.com/adegoodyer/overwatch/internal/prompts"
	"github.com/adegoodyer/overwatch/internal/sessions"
)

// Sessions is the running Claude Code sessions.
type Sessions interface {
	Current() []sessions.Session
	Dismiss(id string) (bool, error)
}

// Prompts is the permission prompts waiting for an answer.
type Prompts interface {
	Current() []prompts.Prompt
	Answer(id string, allow bool) (bool, error)
	Reply(id string, replies []prompts.Reply) (bool, error)
}

// question is a prompt with what its form needs.
type question struct {
	prompts.Prompt
	Token string
	Quick []string
}

// Simple is one question with one answer, which takes a single click.
func (q question) Simple() bool { return len(q.Questions) == 1 && !q.Questions[0].Multi }

// Said is what Claude says the tool call is for.
func (q question) Said() string {
	for _, f := range q.Fields {
		if f.Name == "description" {
			return f.Value
		}
	}
	return ""
}

// Long are the fields that need room of their own, and Short the rest: together with Said they are all of them.
func (q question) Long() []prompts.Field  { return q.sized(true) }
func (q question) Short() []prompts.Field { return q.sized(false) }

func (q question) sized(long bool) []prompts.Field {
	var out []prompts.Field
	said := false
	for _, f := range q.Fields {
		if f.Name == "description" && !said {
			said = true
			continue
		}
		if long == (f.Name == "command" || len(f.Value) > 60 || strings.Contains(f.Value, "\n")) {
			out = append(out, f)
		}
	}
	return out
}

// quick are the replies that fit any question.
var quick = []string{"Go with your recommendation", "Not now", "Explain more before I decide"}

// work is a session with what it is working on, as far as its last path says.
type work struct {
	sessions.Session
	CSRF     string // for its Dismiss button; empty while it is working
	OpenURL  string // the page with its card open, or without it when it is
	Shown    bool   // the reader opened its card
	Bars     []bar
	Told     string // its timeline in words
	Prompts  []question
	P        *board.Project
	V        *board.View
	Worktree string
	Repo     string // when it is in a repo and no project
}

// Blocked is whether the session can't go on without the reader.
func (w work) Blocked() bool {
	return w.State == sessions.Waiting || w.Asks && w.State == sessions.Idle && w.Running == 0
}

var (
	// the only links to VS Code that are made: they come from files, and a link can do more than open a window
	vscodeWindow = regexp.MustCompile(`^vscode://(file|vscode-remote/wsl(\+|%2B)[\w.-]+)/[^?#"'<>\s]*$`)
	sessionID    = regexp.MustCompile(`^[\w-]{1,100}$`)
)

// WindowURL is the link that brings up the session's VS Code window, if it is in one.
func (w work) WindowURL() template.URL {
	if !vscodeWindow.MatchString(w.Link) || !sessionID.MatchString(w.ID) {
		return ""
	}
	return template.URL(w.Link) //nolint:gosec // matched just above
}

// ChatURL is the link that opens the session in the VS Code window used last. In any other window than its own it would
// start a second copy of the chat, so the page follows WindowURL first.
func (w work) ChatURL() template.URL {
	return template.URL("vscode://anthropic.claude-code/open?session=" + url.QueryEscape(w.ID)) //nolint:gosec // escaped
}

// Elsewhere says where to answer a session that waits and has nothing to answer here.
func (w work) Elsewhere() string {
	if w.State != sessions.Waiting || len(w.Prompts) > 0 {
		return ""
	}
	in := "in VS Code"
	if !strings.HasPrefix(w.Window, "VS Code") {
		in = "in its terminal"
	}
	switch {
	case strings.HasPrefix(w.For, "you "): // after an error: a message of the reader's own
		return ""
	case w.Muted:
		return "Answer it " + in + ". This session has touched a folder you keep out of Overwatch, so what it asks isn't shown here."
	}
	return "Answer it " + in + "."
}

// Step is where the project is.
func (w work) Step() *docs.Step {
	if w.V == nil {
		return nil
	}
	return w.V.Summary.Next
}

// URL is the project's page, in the worktree's version when it has one.
func (w work) URL() string { return board.PageURL(w.P, w.V, "") }

type free struct {
	P    *board.Project
	V    *board.View
	Step *docs.Step
	URL  string
}

// quietAfter is how long a session that finished its turn stays among those that need the reader.
const quietAfter = 4 * time.Hour

type sessionsPage struct {
	Needs, Read, Working []work // Read: finished, with nothing asked
	Quiet                []work // empty, or finished long ago: probably closed, or left for another day
	Free                 []free
	Runs                 []work // those in the timeline: Needs, Read and Working
	Cards                []work // over the page: the chosen session, then those with a prompt to answer, the oldest first
	Scale                scale
	Notice               string
	Feed                 feed
}

// sessions is the running sessions, those that need the reader first.
func (s *Server) sessions(w http.ResponseWriter, r *http.Request) {
	if s.opts.Sessions == nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	p := s.livePage("Sessions")
	out := s.running(r, s.opts.Boards.Current())
	p.Data, p.Count = out, len(out.Needs)
	s.render(w, "sessions", p)
}

// sorted puts the sessions in their groups and in order, the starred projects' first in each.
func (s *Server) sorted(b *board.Board) (needs, read, working, quiet []work) {
	asked := map[string][]question{}
	if s.opts.Prompts != nil {
		for _, q := range s.opts.Prompts.Current() {
			asked[q.Session] = append(asked[q.Session], question{q, s.csrf, quick})
		}
	}
	for _, one := range s.opts.Sessions.Current() {
		k := place(b, one)
		k.Prompts = asked[one.ID]
		if len(k.Prompts) > 0 { // whatever else the session or its agents are doing
			k.State, k.For, k.Since = sessions.Waiting, "permission", k.Prompts[0].Since
			if len(k.Prompts[0].Questions) > 0 {
				k.For = "an answer"
			}
			one = k.Session
		}
		if one.State == sessions.Waiting || one.State == sessions.Idle && one.Running == 0 {
			k.CSRF = s.csrf
		}
		if one.State == sessions.Idle && one.Running == 0 && (one.Empty || time.Since(one.Since) > quietAfter) {
			quiet = append(quiet, k)
			continue
		}
		// one with tasks still going comes back by itself when they end
		if one.State == sessions.Busy || one.State == sessions.Idle && one.Running > 0 {
			working = append(working, k)
		} else if k.Blocked() {
			needs = append(needs, k)
		} else {
			read = append(read, k)
		}
	}
	longest := func(a, z work) int { return a.Since.Compare(z.Since) }
	slices.SortStableFunc(working, longest)
	slices.SortStableFunc(read, longest)
	slices.SortStableFunc(quiet, func(a, z work) int { return longest(z, a) })
	slices.SortStableFunc(needs, longest)
	for _, list := range [][]work{needs, read, working, quiet} {
		starredFirst(s, list, func(w work) bool { return s.starred(w.P) })
	}
	// waiting before idle, starred or not: it is stopped halfway
	slices.SortStableFunc(needs, func(a, z work) int { return strings.Compare(z.State, a.State) })
	return needs, read, working, quiet
}

// running is the Sessions page: the sessions in their groups, and the projects nobody is working on.
func (s *Server) running(r *http.Request, b *board.Board) sessionsPage {
	out := sessionsPage{Notice: s.opts.Boards.Notice(), Feed: s.feed(r, b, onOverview, nil), Scale: newScale(r)}
	out.Needs, out.Read, out.Working, out.Quiet = s.sorted(b)
	taken := map[*board.Project]bool{}
	for _, w := range slices.Concat(out.Needs, out.Read, out.Working) {
		if w.P != nil {
			taken[w.P] = true
		}
	}
	for _, pr := range b.Projects {
		if v := pr.Default(); v != nil && !taken[pr] && v.Summary.Next != nil && v.Summary.Stage != "retired" {
			out.Free = append(out.Free, free{P: pr, V: v, Step: v.Summary.Next, URL: board.PageURL(pr, v, "") + "#" + v.Summary.Next.Anchor})
		}
	}
	slices.SortStableFunc(out.Free, func(a, z free) int { return z.P.Modified().Compare(a.P.Modified()) })
	starredFirst(s, out.Free, func(f free) bool { return s.starred(f.P) })
	out.Runs = slices.Concat(out.Needs, out.Read, out.Working)
	chosen := r.URL.Query().Get("open")
	for _, list := range [][]work{out.Runs, out.Quiet} {
		for i := range list {
			w := &list[i]
			w.Bars, w.Told, w.OpenURL = out.Scale.bars(*w), out.Scale.told(*w), with(r, "open", w.ID)
			if w.ID == chosen { // its line and its card close it again
				w.Shown, w.OpenURL = true, with(r, "open", "")
				out.Cards = append(out.Cards, *w)
			}
		}
	}
	for _, w := range out.Runs {
		if len(w.Prompts) > 0 && w.ID != chosen {
			out.Cards = append(out.Cards, w)
		}
	}
	return out
}

// answer allows or denies one permission prompt, or answers its questions.
func (s *Server) answer(w http.ResponseWriter, r *http.Request) {
	if !s.formOK(w, r) {
		return
	}
	var ok bool
	var err error
	id, given := r.PathValue("id"), r.PostForm.Get("answer")
	switch given {
	case "allow", "deny":
		ok, err = s.opts.Prompts.Answer(id, given == "allow")
	case "reply":
		replies, fine := s.replies(id, r.PostForm)
		if !fine {
			http.Error(w, "every question needs an answer - go back and pick or write one", http.StatusBadRequest)
			return
		}
		ok, err = s.opts.Prompts.Reply(id, replies)
	default:
		http.Error(w, "the answer is allow, deny or reply", http.StatusBadRequest)
		return
	}
	switch {
	case err != nil:
		s.opts.Log.Error("the answer couldn't be saved", "error", err.Error())
		http.Error(w, "the answer couldn't be saved, so answer in VS Code - see Overwatch's log", http.StatusInternalServerError)
		return
	case ok:
		s.opts.Log.Info("prompt answered", "answer", given)
	}
	// one that is no longer open was answered in Claude Code: the page shows how it is now
	http.Redirect(w, r, "/sessions", http.StatusSeeOther)
}

// replies reads a form's answers: q0 has the options picked for the first question and t0 the words written for it, and
// quick is one of the ready-made replies, for them all. A prompt that has gone has no questions, which is fine.
func (s *Server) replies(id string, form url.Values) ([]prompts.Reply, bool) {
	open := s.opts.Prompts.Current()
	i := slices.IndexFunc(open, func(p prompts.Prompt) bool { return p.ID == id })
	if i < 0 {
		return nil, true
	}
	ready := ""
	if form.Has("quick") {
		n, err := strconv.Atoi(form.Get("quick"))
		if err != nil || n < 0 || n >= len(quick) {
			return nil, false
		}
		ready = quick[n]
	}
	out := make([]prompts.Reply, len(open[i].Questions))
	for q := range out {
		if ready != "" {
			out[q].Text = ready
			continue
		}
		n := strconv.Itoa(q)
		for _, v := range form["q"+n] {
			p, err := strconv.Atoi(v)
			if err != nil {
				return nil, false
			}
			out[q].Picks = append(out[q].Picks, p)
		}
		out[q].Text = strings.TrimSpace(form.Get("t" + n))
		if out[q].Text != "" && !open[i].Questions[q].Multi {
			out[q].Picks = nil // words of the reader's own replace the option
		}
		if out[q].Text == "" && len(out[q].Picks) == 0 {
			return nil, false
		}
	}
	return out, true
}

// dismiss takes a session off the page until it next does something.
func (s *Server) dismiss(w http.ResponseWriter, r *http.Request) {
	if !s.formOK(w, r) {
		return
	}
	// one that has gone or started again since the page was made needs nothing: the page shows how it is now
	if _, err := s.opts.Sessions.Dismiss(r.PathValue("id")); err != nil {
		s.opts.Log.Error("the dismissed sessions couldn't be saved", "error", err.Error())
	}
	http.Redirect(w, r, "/sessions", http.StatusSeeOther)
}

// place finds the project a session's path is in.
func place(b *board.Board, one sessions.Session) work {
	at := b.Place(one.Path)
	return work{Session: one, P: at.Project, V: at.View, Repo: at.Repo, Worktree: at.Checkout}
}
