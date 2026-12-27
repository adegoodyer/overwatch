package http

import (
	"net/http"

	"github.com/adegoodyer/overwatch/internal/graph"
)

type yoursPage struct {
	Ready  []graph.Own
	Coming []graph.Coming
	Waits  int // the steps in Coming
	Total  int
	Word   string
	Notice string
}

// yours is the Your steps page. It lists every open step marked as the reader's own, in the default version of each project.
func (s *Server) yours(w http.ResponseWriter, _ *http.Request) {
	p := s.livePage("Your steps")
	b := s.opts.Boards.Current()
	out := yoursPage{Word: s.opts.Yours, Notice: s.opts.Boards.Notice()}
	out.Ready, out.Coming = graph.Yours(b)
	starredFirst(s, out.Ready, func(o graph.Own) bool { return s.starred(o.P) })
	starredFirst(s, out.Coming, func(c graph.Coming) bool { return s.starred(c.Next.P) })
	for _, c := range out.Coming {
		out.Waits += 1 + len(c.More)
	}
	out.Total = len(out.Ready) + out.Waits
	p.Data = out
	s.render(w, "yours", p)
}
