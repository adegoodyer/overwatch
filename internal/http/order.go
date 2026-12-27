package http

import (
	"cmp"
	"net/http"
	"slices"
	"time"

	"github.com/adegoodyer/overwatch/internal/board"
	"github.com/adegoodyer/overwatch/internal/docs"
	"github.com/adegoodyer/overwatch/internal/order"
)

// orderChoice is one way to sort the home page's list.
type orderChoice struct {
	By, Name, About string
	On              bool
}

var orders = []orderChoice{
	{By: order.Finish, Name: "Finish what's started", About: "Each project's earliest unfinished phase first. Projects you worked on last come first."},
	{By: order.Unblock, Name: "Unblock the most", About: "What the most other steps need first, going by the Needs column of the roadmaps."},
	{By: order.Kind, Name: "By kind", About: "All the steps to do together, then all the decisions and so on."},
}

// arrange sorts what waits the way the reader chose, with the lines they put first on top. Starred projects come before
// the others in each way, unless Settings says otherwise.
func (s *Server) arrange(list []waiting) {
	pinned, by := s.opts.Order.Pinned(), s.opts.Order.By()
	for i := range list {
		list[i].Pinned = slices.Contains(pinned, list[i].Key)
	}
	kind := func(a, z waiting) int {
		return cmp.Compare(slices.Index(waitingKinds, a.Kind), slices.Index(waitingKinds, z.Kind))
	}
	slices.SortStableFunc(list, func(a, z waiting) int {
		if a.Pinned || z.Pinned {
			if a.Pinned && z.Pinned {
				return cmp.Compare(slices.Index(pinned, a.Key), slices.Index(pinned, z.Key))
			}
			if a.Pinned {
				return -1
			}
			return 1
		}
		first := 0
		switch by {
		case order.Unblock:
			first = cmp.Compare(z.Holds, a.Holds)
		case order.Kind:
			first = kind(a, z)
		}
		// by the day, so that saving a file doesn't move the projects about
		return cmp.Or(first, s.starRank(a.P)-s.starRank(z.P), cmp.Compare(day(z.worked()), day(a.worked())),
			cmp.Compare(a.group(), z.group()), cmp.Compare(a.Phase, z.Phase), kind(a, z))
	})
}

func day(t time.Time) string { return t.Local().Format(time.DateOnly) }

// worked is when its project was last worked on, in any checkout, or its worktree when it has no project.
func (x waiting) worked() time.Time {
	if x.P == nil {
		return x.Idle
	}
	var last time.Time
	for _, v := range append([]*board.View{x.P.Main}, x.P.Worktrees...) {
		if v != nil && v.Modified.After(last) {
			last = v.Modified
		}
	}
	return last
}

func (x waiting) group() string {
	if x.P == nil {
		return x.Where
	}
	return x.P.ID
}

// phaseAt is where a step's phase comes in the roadmap.
func phaseAt(v *board.View, st docs.Step) int {
	return slices.IndexFunc(v.Roadmap.Phases, func(ph docs.Phase) bool {
		return slices.ContainsFunc(ph.Steps, func(o docs.Step) bool { return o.Anchor == st.Anchor })
	})
}

// phaseNow is where the first phase with something left to do comes, which is when an open question matters: before
// everything else in a project that isn't being built yet.
func phaseNow(v *board.View) int {
	if v.Summary.Stage == "specification" {
		return -1
	}
	i := slices.IndexFunc(v.Roadmap.Phases, func(ph docs.Phase) bool { return slices.ContainsFunc(ph.Steps, docs.Step.Open) })
	if i < 0 {
		return len(v.Roadmap.Phases)
	}
	return i
}

// sortWaiting chooses how the home page's list is sorted.
func (s *Server) sortWaiting(w http.ResponseWriter, r *http.Request) {
	if !s.formOK(w, r) {
		return
	}
	by := r.PostForm.Get("by")
	if !slices.ContainsFunc(orders, func(x orderChoice) bool { return x.By == by }) {
		http.Error(w, "that isn't one of the choices", http.StatusBadRequest)
		return
	}
	if err := s.opts.Order.Sort(by); err != nil {
		s.opts.Log.Error("the order couldn't be saved", "error", err.Error())
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// pin puts a line of the home page first or takes it back.
func (s *Server) pin(w http.ResponseWriter, r *http.Request) {
	if !s.formOK(w, r) {
		return
	}
	all, _ := s.waiting(s.opts.Boards.Current(), time.Now())
	var listed []string
	for _, x := range all {
		listed = append(listed, x.Key)
	}
	if key := r.PostForm.Get("key"); slices.Contains(listed, key) { // one dealt with in the meantime has gone
		if err := s.opts.Order.Pin(key, r.PostForm.Get("on") == "1", listed); err != nil {
			s.opts.Log.Error("the order couldn't be saved", "error", err.Error())
		}
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
