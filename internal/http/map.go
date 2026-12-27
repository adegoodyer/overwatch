package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/adegoodyer/overwatch/internal/board"
	"github.com/adegoodyer/overwatch/internal/graph"
)

// mapPage is a map, or the same graph as a list on a page of its own: the list also reaches a reader the drawing doesn't.
type mapPage struct {
	View     string // map or list
	MapURL   string
	ListURL  string
	GraphURL string
	Criteria bool // there are some to switch on
	List     []mapList
	projectPage
}

type mapList struct {
	P      *board.Project // on the page of every project, as is MapURL, its map with every step
	MapURL string
	graph.Box
	Rows []mapRow
}

type mapRow struct {
	graph.Node
	After string   // what joins it to the row before it: graph.Order, graph.Needs or nothing
	Far   []string // what it needs apart from the row before it, which an arrow shows
	Needs []string // what it needs, by number, with the project's name when it is another's
}

func (s *Server) projectMap(w http.ResponseWriter, r *http.Request)  { s.projectSteps(w, r, "map") }
func (s *Server) projectList(w http.ResponseWriter, r *http.Request) { s.projectSteps(w, r, "list") }

// movedTo leads from a page's old last part to its new one, in the same version of the project.
func movedTo(old, now string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		to := strings.TrimSuffix(r.URL.EscapedPath(), old) + now
		if r.URL.RawQuery != "" {
			to += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, to, http.StatusMovedPermanently)
	}
}

// under is a page below a project's own, in one version of it.
func under(p *board.Project, v *board.View, page string) string {
	path, query, found := strings.Cut(board.PageURL(p, v, ""), "?")
	if found {
		query = "?" + query
	}
	return path + "/" + page + query
}

func (s *Server) projectSteps(w http.ResponseWriter, r *http.Request, view string) {
	pp, ok := s.lookup(w, r)
	if !ok {
		return
	}
	pp.Phases = true
	g := graph.Project(s.opts.Boards.Current(), pp.P, pp.V)
	at := func(page string) string { return under(pp.P, pp.V, page) }
	p := pp.live
	p.Title = phasesTitle(view) + " - " + pp.P.Name
	s.renderSteps(w, view, p, mapPage{MapURL: at("phases/map"), ListURL: at("phases"), GraphURL: at("graph.json"), Criteria: len(g.Criteria) > 0, List: listed(g), projectPage: pp})
}

// phases is every project's phases, each project as a list or a small map.
func (s *Server) phases(w http.ResponseWriter, _ *http.Request) {
	p := s.livePage("Phases")
	b := s.opts.Boards.Current()
	list := listed(graph.Portfolio(b))
	byID := map[string]*board.Project{}
	for _, pr := range b.Projects {
		byID[pr.ID] = pr
	}
	for i := range list {
		if pr := byID[list[i].Group]; pr != nil {
			list[i].P, list[i].MapURL = pr, under(pr, pr.Default(), "phases/map")
		}
	}
	starredFirst(s, list, func(l mapList) bool { return s.starred(l.P) })
	p.Data = list
	s.render(w, "phases", p)
}

func phasesTitle(view string) string {
	if view == "map" {
		return "Phases map"
	}
	return "Phases"
}

func (s *Server) renderSteps(w http.ResponseWriter, view string, p page, d mapPage) {
	d.View = view
	p.Data = d
	p.Canvas = view == "map" && len(d.List) > 0
	s.render(w, view, p)
}

func (s *Server) projectGraph(w http.ResponseWriter, r *http.Request) {
	pp, ok := s.lookup(w, r)
	if !ok {
		return
	}
	writeJSON(w, graph.Project(s.opts.Boards.Current(), pp.P, pp.V))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func listed(g graph.Graph) []mapList {
	box, boxes := map[string]int{}, make([]mapList, len(g.Boxes))
	for i, b := range g.Boxes {
		box[b.ID], boxes[i].Box = i, b
	}
	nodes := map[string]graph.Node{}
	for _, n := range g.Nodes {
		nodes[n.ID] = n
	}
	needs, far := map[string][]string{}, map[string][]string{}
	above, after := map[string]string{}, map[string]string{} // the row before each, and what joins them
	for i := 1; i < len(g.Nodes); i++ {
		if g.Nodes[i].Box == g.Nodes[i-1].Box {
			above[g.Nodes[i].ID] = g.Nodes[i-1].ID
		}
	}
	for _, e := range g.Edges {
		joins := above[e.To] == e.From && e.From != ""
		if joins && (e.Kind == graph.Needs || e.Kind == graph.Order) {
			after[e.To] = e.Kind
		}
		if e.Kind != graph.Needs {
			continue
		}
		from, to := nodes[e.From], nodes[e.To]
		name := from.Label
		if name == "" {
			name = from.Title
		}
		if a, b := g.Boxes[box[from.Box]], g.Boxes[box[to.Box]]; a.Group != b.Group {
			name = a.Project + " " + name
		}
		needs[e.To] = append(needs[e.To], name)
		if !joins {
			far[e.To] = append(far[e.To], name)
		}
	}
	for _, n := range g.Nodes {
		l := &boxes[box[n.Box]]
		l.Rows = append(l.Rows, mapRow{Node: n, After: after[n.ID], Far: far[n.ID], Needs: append(needs[n.ID], n.Missing...)})
	}
	return boxes
}
