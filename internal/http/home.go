package http

import (
	"cmp"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/adegoodyer/overwatch/internal/board"
	"github.com/adegoodyer/overwatch/internal/docs"
	"github.com/adegoodyer/overwatch/internal/graph"
)

// atFirst is how many waiting things the home page shows before the rest are folded away.
const atFirst = 10

// left is how long a worktree goes without a sign of work before the home page asks about it.
const left = 24 * time.Hour

// The kinds of thing that wait for the reader, in the order of the filter.
const (
	do     = "Do"
	decide = "Decide"
	check  = "Check"
	review = "Review"
	merge  = "Merge"
	tidy   = "Tidy"
)

var waitingKinds = []string{do, decide, check, review, merge, tidy}

// Finished work comes before the first phase, and clearing up after the last.
const (
	beforeAll = -2
	afterAll  = 1 << 20
)

// waiting is one thing that only the reader can move forward.
type waiting struct {
	Key    string // what it is remembered by when it is put first
	Pinned bool
	Phase  int // where its phase comes in the roadmap
	Kind   string
	P      *board.Project // nil for a worktree that changes no project or several
	Where  string         // what to call it then
	Title  string
	More   int    // how many others of its kind the project has
	Detail string // a line below the title
	URL    string
	Holds  int       // how many steps wait for it
	Idle   time.Time // a worktree's last sign of work
}

// news is what changed in one project.
type news struct {
	P         *board.Project
	Steps     []docs.Step // done
	Phases    []string    // finished with them
	Said      []string    // the other changes, counted
	at        time.Time
	met       int
	decisions int
	asked     int
	closed    int
	status    string
	releases  []string // the newest first
}

type homePage struct {
	Notice      string
	Word        string // marks a step as the reader's
	Kinds       []choice
	Kind        string
	Sorts       []orderChoice
	Sort        string // the name of the one in use
	Total       int
	First, Rest []waiting
	Later       []waiting // questions with a note in place of an answer
	From        time.Time
	Spans       []choice
	Span        string
	News        []news
	Edited      []*board.Project // only their words changed
	Quiet       int
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	if s.opts.Sessions != nil && r.URL.Query().Has("open") { // the sessions were here up to v0.10
		http.Redirect(w, r, "/sessions?"+r.URL.RawQuery, http.StatusSeeOther)
		return
	}
	now := time.Now()
	if r.Header.Get("HX-Request") == "" { // a page that updates by itself isn't someone looking
		if err := s.opts.Visits.Open(now); err != nil {
			s.opts.Log.Error("the visit couldn't be saved", "error", err.Error())
		}
	}
	p := s.livePage("Home")
	b := s.opts.Boards.Current()
	d := homePage{Notice: s.opts.Boards.Notice(), Word: s.opts.Yours}

	all, later := s.waiting(b, now)
	count := map[string]int{}
	for _, x := range all {
		count[x.Kind]++
	}
	d.Kind = r.URL.Query().Get("kind")
	if count[d.Kind] == 0 {
		d.Kind = ""
	}
	d.Kinds = []choice{{Label: "All", N: len(all), URL: with(r, "kind", ""), On: d.Kind == ""}}
	for _, k := range waitingKinds {
		if count[k] > 0 {
			d.Kinds = append(d.Kinds, choice{Label: k, N: count[k], URL: with(r, "kind", k), On: d.Kind == k})
		}
	}
	d.Total = len(all)
	for _, x := range orders {
		if x.On = x.By == s.opts.Order.By(); x.On {
			d.Sort = x.Name
		}
		d.Sorts = append(d.Sorts, x)
	}
	if d.Kind != "" {
		all = slices.DeleteFunc(all, func(x waiting) bool { return x.Kind != d.Kind })
	}
	d.First, d.Later = all, later
	if len(all) > atFirst+1 { // folding a single one saves nothing
		d.First, d.Rest = all[:atFirst], all[atFirst:]
	}

	d.From, d.Span = s.opts.Visits.From(now), r.URL.Query().Get("since")
	switch d.Span {
	case "day":
		d.From = now.Add(-24 * time.Hour)
	case "week":
		d.From = now.AddDate(0, 0, -7)
	default:
		d.Span = ""
	}
	for _, c := range [][2]string{{"Last visit", ""}, {"24 hours", "day"}, {"7 days", "week"}} {
		d.Spans = append(d.Spans, choice{Label: c[0], URL: with(r, "since", c[1]), On: d.Span == c[1]})
	}
	d.News, d.Edited, d.Quiet = s.news(b, d.From)
	p.Data = d
	s.render(w, "home", p)
}

// markRead starts the news from now.
func (s *Server) markRead(w http.ResponseWriter, r *http.Request) {
	if !s.formOK(w, r) {
		return
	}
	if err := s.opts.Visits.Read(time.Now()); err != nil {
		s.opts.Log.Error("the visit couldn't be saved", "error", err.Error())
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// waiting is everything that only the reader can move forward, in the order the reader chose. Questions that have
// a note, such as "after v1.0", were put off on purpose and are apart.
func (s *Server) waiting(b *board.Board, now time.Time) (out, later []waiting) {
	ready, _ := graph.Yours(b)
	for _, o := range ready {
		if o.P.Default().Summary.Stage != "retired" && !inWorktree(o.P, func(v *board.View) bool { return ticked(v, o.Step) }) {
			title := o.Step.Name
			if n := o.Step.Label(); n != "" {
				title = n + " " + title
			}
			out = append(out, waiting{Key: do + " " + o.P.ID + " " + o.Step.Anchor, Phase: phaseAt(o.P.Default(), o.Step), Kind: do, P: o.P, Title: title, Detail: o.Step.Part, URL: o.URL, Holds: o.Holds})
		}
	}
	for _, p := range b.Projects {
		v := p.Default()
		if v == nil || v.Summary.Stage == "retired" {
			continue
		}
		var open, noted []docs.Question
		for _, q := range v.Spec.Questions {
			switch {
			case q.Closed:
			case strings.Trim(q.Answer, " -–?") == "":
				open = append(open, q)
			default:
				noted = append(noted, q)
			}
		}
		if len(open) > 0 {
			x := waiting{Key: decide + " " + p.ID, Phase: phaseNow(v), Kind: decide, P: p, Title: open[0].Text, More: len(open) - 1, URL: board.PageURL(p, v, "") + "#" + open[0].Anchor}
			if v.Summary.Stage == "specification" {
				x.Detail = "an open question, to answer before building starts"
			}
			out = append(out, x)
		}
		for _, q := range noted {
			later = append(later, waiting{Kind: decide, P: p, Title: q.Text, Detail: q.Answer, URL: board.PageURL(p, v, "") + "#" + q.Anchor})
		}
		out = append(out, unchecked(p, v)...)
		var records []docs.ADR
		for _, a := range v.ADRs {
			if a.Status == "proposed" {
				records = append(records, a)
			}
		}
		if len(records) > 0 {
			x := waiting{Key: review + " " + p.ID, Phase: phaseNow(v), Kind: review, P: p, Title: records[0].Title, More: len(records) - 1, Detail: "a decision that is still proposed", URL: board.PageURL(p, v, "")}
			for _, d := range v.Docs {
				if d.ADR != nil && d.ADR.Number == records[0].Number {
					x.URL = board.PageURL(p, v, d.Key)
				}
			}
			out = append(out, x)
		}
	}
	for _, t := range s.linked(b) {
		if now.Sub(t.C.Active) < left {
			continue
		}
		x := waiting{Key: "worktree " + t.C.Repo + " " + t.C.Name, Phase: beforeAll, Kind: merge, Where: t.C.Repo, Title: t.C.Name, Detail: "merge it, or remove it if it isn't wanted", URL: "/worktrees", Idle: t.C.Active}
		if !t.C.Ahead && len(t.Projects) == 0 {
			x.Kind, x.Phase, x.Detail = tidy, afterAll, "nothing in it that isn't merged, so it can probably go"
		}
		if len(t.Projects) == 1 {
			x.P, x.URL = t.Projects[0].P, board.PageURL(t.Projects[0].P, t.Projects[0].V, "")
		}
		out = append(out, x)
	}
	s.arrange(out)
	slices.SortStableFunc(later, func(a, z waiting) int { return s.starRank(a.P) - s.starRank(z.P) })
	return out, later
}

// inWorktree says whether something holds in one of a project's worktrees. What is ticked there has been dealt with: the
// worktree is what is left to merge.
func inWorktree(p *board.Project, holds func(*board.View) bool) bool {
	return slices.ContainsFunc(p.Worktrees, holds)
}

func ticked(v *board.View, s docs.Step) bool {
	return slices.ContainsFunc(v.Roadmap.Phases, func(ph docs.Phase) bool {
		return slices.ContainsFunc(ph.Steps, func(o docs.Step) bool { return o.Anchor == s.Anchor && !o.Open() })
	})
}

func met(v *board.View, c docs.Criterion) bool {
	return slices.ContainsFunc(v.UAT.Phases, func(ph docs.UATPhase) bool {
		return slices.ContainsFunc(ph.Criteria, func(o docs.Criterion) bool { return o.Anchor == c.Anchor && (o.Ticked || o.NA) })
	})
}

// starRank puts a starred project before the others, unless Settings says otherwise.
func (s *Server) starRank(p *board.Project) int {
	if s.opts.Stars.First() && s.starred(p) {
		return 0
	}
	return 1
}

// unchecked is the phases that are built but not accepted: every step done, with criteria left for a person to check.
// They are the criteria the steps name or, when they name none, those of the same phase of the acceptance tests. One
// that a test covers, or that a step still to do names, is left out.
func unchecked(p *board.Project, v *board.View) []waiting {
	type crit struct {
		docs.Criterion
		title string
	}
	byID, coming := map[string]crit{}, map[string]bool{}
	for _, ph := range v.UAT.Phases {
		for _, c := range ph.Criteria {
			if _, ok := byID[c.ID]; !ok {
				byID[c.ID] = crit{c, ph.ID}
			}
		}
	}
	for _, ph := range v.Roadmap.Phases {
		for _, st := range ph.Steps {
			if st.Open() {
				for _, c := range st.Criteria {
					coming[c] = true
				}
			}
		}
	}
	var out []waiting
	for i, ph := range v.Roadmap.Phases {
		if len(ph.Steps) == 0 || slices.ContainsFunc(ph.Steps, docs.Step.Open) {
			continue
		}
		var ids []string
		for _, st := range ph.Steps {
			ids = append(ids, st.Criteria...)
		}
		if len(ids) == 0 {
			for _, u := range v.UAT.Phases {
				if u.ID == ph.ID {
					for _, c := range u.Criteria {
						ids = append(ids, c.ID)
					}
				}
			}
		}
		var open []crit
		seen := map[string]bool{}
		for _, id := range ids {
			if c, ok := byID[id]; ok && !seen[id] && !c.Ticked && !c.NA && !c.Automated && !coming[id] && !inWorktree(p, func(w *board.View) bool { return met(w, c.Criterion) }) {
				open = append(open, c)
			}
			seen[id] = true
		}
		if len(open) == 0 {
			continue
		}
		name := ph.Title
		if id := graph.PhaseID(ph.ID); id != "" {
			name = "phase " + id + ", " + ph.Title
		}
		title := open[0].Text
		if n := open[0].Label(); n != "" {
			title = n + " " + title
		}
		out = append(out, waiting{Key: check + " " + p.ID + " " + ph.ID + " " + ph.Title, Phase: i, Kind: check, P: p, Title: title, More: len(open) - 1, Detail: "left over from " + name, URL: board.PageURL(p, v, "") + "#" + open[0].Anchor})
	}
	return out
}

var happened = regexp.MustCompile(`^((?:step|criterion|question|decision) \S+|a step|criterion) (done|set aside|reopened|ticked|unticked|closed|asked|\w+): (.*)$`)

// news adds up what changed since then, by project. A step ticked in a worktree is ticked again on the default branch when
// that is merged, and one can be ticked and reopened: each counts once, as it was left.
func (s *Server) news(b *board.Board, from time.Time) (out []news, edited []*board.Project, quiet int) {
	byID, seen := map[string]*news{}, map[string]bool{}
	for _, e := range s.opts.Boards.Events() { // newest first
		if !e.Time.After(from) {
			break
		}
		p := b.Project(e.Repo, e.Project)
		if e.Project == "" || p == nil {
			continue
		}
		n := byID[p.ID]
		if n == nil {
			n = &news{P: p, at: e.Time}
			byID[p.ID] = n
		}
		if e.Kind == "status" && n.status == "" {
			n.status = e.Text
			continue
		}
		if e.Kind == "release" {
			n.releases = append(n.releases, e.Text)
			continue
		}
		m := happened.FindStringSubmatch(e.Text)
		if m == nil {
			continue
		}
		key := p.ID + " " + m[1]
		if m[1] == "a step" || m[1] == "criterion" { // the doc has no numbers
			key += m[3]
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		switch e.Kind + " " + m[2] {
		case "step-done done", "step-done set aside":
			n.step(p.Version(e.Checkout), strings.TrimPrefix(m[1], "step "), m[3])
		case "criterion-ticked ticked":
			n.met++
		case "question-closed closed":
			n.closed++
		case "question-closed asked":
			n.asked++
		}
		if e.Kind == "adr-status" {
			n.decisions++
		}
	}
	for _, p := range b.Projects {
		n := byID[p.ID]
		if n == nil {
			if v := p.Default(); v != nil && v.Summary.Stage != "retired" {
				quiet++
			}
			continue
		}
		n.say()
		if len(n.Steps) == 0 && len(n.Said) == 0 {
			edited = append(edited, p)
			continue
		}
		out = append(out, *n)
	}
	slices.SortStableFunc(out, func(a, z news) int { return cmp.Or(s.starRank(a.P)-s.starRank(z.P), z.at.Compare(a.at)) })
	return out, edited, quiet
}

// step adds a step that was done, and its phase when that is finished now.
func (n *news) step(v *board.View, id, text string) {
	if v != nil {
		for _, ph := range v.Roadmap.Phases {
			for _, st := range ph.Steps {
				if st.Label() != id && (id != "a step" || !strings.HasPrefix(st.Text, strings.TrimSuffix(text, "..."))) {
					continue
				}
				n.Steps = append(n.Steps, st)
				name := ph.Title
				if id := graph.PhaseID(ph.ID); id != "" {
					name = "phase " + id
				}
				if !slices.ContainsFunc(ph.Steps, docs.Step.Open) && !slices.Contains(n.Phases, name) {
					n.Phases = append(n.Phases, name)
				}
				return
			}
		}
	}
	n.Steps = append(n.Steps, docs.Step{Name: text}) // it has gone from the doc since
}

// say puts the counts in words.
func (n *news) say() {
	slices.Reverse(n.Steps) // oldest first, as they were done
	add := func(count int, one, many string) {
		if count > 0 {
			n.Said = append(n.Said, plural(count, one, many))
		}
	}
	n.Said = append(n.Said, n.releases...)
	for _, ph := range slices.Backward(n.Phases) {
		n.Said = append(n.Said, ph+" finished")
	}
	add(n.met, "criterion met", "criteria met")
	add(n.decisions, "decision updated", "decisions updated")
	add(n.closed, "question answered", "questions answered")
	add(n.asked, "new question", "new questions")
	if n.status != "" {
		n.Said = append(n.Said, n.status)
	}
}

// touchesStarred is whether a worktree changes a starred project.
func (s *Server) touchesStarred(t worktree) bool {
	return slices.ContainsFunc(t.Projects, func(p worktreeProject) bool { return s.starred(p.P) })
}
