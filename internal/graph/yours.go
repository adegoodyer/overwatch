package graph

import (
	"slices"

	"github.com/adegoodyer/overwatch/internal/board"
	"github.com/adegoodyer/overwatch/internal/docs"
)

// Own is an open step marked as the reader's own, with what it still waits for.
type Own struct {
	P     *board.Project
	Phase string
	Step  docs.Step
	URL   string
	After []Wait // empty when the step can start
	Holds int    // how many unfinished steps need it, directly or through others
}

// Wait is an unfinished step that another waits for.
type Wait struct {
	Project string // its project's name, when that is another one
	Step    docs.Step
}

// Coming is one project's steps that can't start yet, in the roadmap's order.
type Coming struct {
	Next Own
	More []Own
}

// Yours is the reader's open steps in the default version of each project: those that can start now and, by project,
// those that can't.
func Yours(b *board.Board) (ready []Own, coming []Coming) {
	x := read(b, nil, nil)
	needed := map[*step][]*step{} // the unfinished steps that name each one
	for _, s := range x.ordered {
		for _, n := range s.needs {
			if s.Open() {
				needed[n] = append(needed[n], s)
			}
		}
	}
	for _, p := range b.Projects {
		var wait []Own
		steps := x.steps[p.ID]
		for i, s := range steps {
			if !s.Yours || !s.Open() {
				continue
			}
			o := Own{P: p, Phase: s.v.Roadmap.Phases[s.phase].Title, Step: s.Step, URL: board.PageURL(p, s.v, "") + "#" + s.Anchor, After: s.after(steps[:i])}
			if len(o.After) == 0 {
				o.Holds = s.holds(needed)
				ready = append(ready, o)
			} else {
				wait = append(wait, o)
			}
		}
		if len(wait) > 0 {
			coming = append(coming, Coming{Next: wait[0], More: wait[1:]})
		}
	}
	return ready, coming
}

// holds counts the steps that can't finish before this one. Only the Needs column counts: the order of a roadmap says
// little about what really waits.
func (s *step) holds(needed map[*step][]*step) int {
	seen := map[*step]bool{s: true}
	for next := []*step{s}; len(next) > 0; next = next[1:] {
		for _, n := range needed[next[0]] {
			if !seen[n] {
				seen[n] = true
				next = append(next, n)
			}
		}
	}
	return len(seen) - 1
}

// after is what the step waits for: the unfinished steps it needs or, when it doesn't say, the nearest unfinished step
// above it, in any phase. The map only looks at the step or phase just above, which would call a v1.0 release ready while
// v0.2 is still to come.
func (s *step) after(above []*step) []Wait {
	if len(s.needs) > 0 {
		var out []Wait
		seen := map[*step]bool{}
		for _, n := range s.needs {
			if n.Open() && !seen[n] {
				seen[n] = true
				out = append(out, n.wait(s.p))
			}
		}
		return out
	}
	for _, a := range slices.Backward(above) {
		if a.Open() && !a.waitsFor(s, map[*step]bool{}) {
			return []Wait{a.wait(s.p)}
		}
	}
	return nil
}

func (s *step) wait(p *board.Project) Wait {
	w := Wait{Step: s.Step}
	if s.p.ID != p.ID {
		w.Project = s.p.Name
	}
	return w
}

// waitsFor says whether the step needs t, directly or through others: t can't then be told to wait for it.
func (s *step) waitsFor(t *step, seen map[*step]bool) bool {
	if seen[s] {
		return false
	}
	seen[s] = true
	return slices.ContainsFunc(s.needs, func(n *step) bool { return n == t || n.waitsFor(t, seen) })
}
