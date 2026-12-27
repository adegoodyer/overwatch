package http

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"

	"github.com/adegoodyer/overwatch/internal/board"
)

// starred says whether the reader starred a project; there is none for a session that isn't in one.
func (s *Server) starred(p *board.Project) bool {
	return p != nil && s.opts.Stars.Has(p.Repo, p.Name)
}

// starredFirst moves what is about a starred project to the top of a list, which otherwise keeps its order. With that
// switched off in Settings it does nothing.
func starredFirst[T any](s *Server, list []T, starred func(T) bool) {
	if !s.opts.Stars.First() {
		return
	}
	rank := func(x T) int {
		if starred(x) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(list, func(a, z T) int { return cmp.Compare(rank(a), rank(z)) })
}

// star stars a project or takes its star away.
func (s *Server) star(w http.ResponseWriter, r *http.Request) {
	if !s.formOK(w, r) {
		return
	}
	p := s.opts.Boards.Current().Project(r.PathValue("repo"), r.PathValue("project"))
	if p == nil {
		s.notFound(w, r)
		return
	}
	if err := s.opts.Stars.Set(p.Repo, p.Name, r.PostForm.Get("on") == "1"); err != nil {
		s.opts.Log.Error("the stars couldn't be saved", "error", err.Error())
	}
	http.Redirect(w, r, "/p/"+url.PathEscape(p.Repo)+"/"+url.PathEscape(p.Name), http.StatusSeeOther)
}

// orderStars chooses whether starred projects come first in every list, for everyone who opens this Overwatch.
func (s *Server) orderStars(w http.ResponseWriter, r *http.Request) {
	if !s.formOK(w, r) {
		return
	}
	first := r.PostForm.Get("first")
	if first != "on" && first != "off" {
		http.Error(w, "that isn't one of the choices", http.StatusBadRequest)
		return
	}
	if err := s.opts.Stars.SetFirst(first == "on"); err != nil {
		s.opts.Log.Error("the stars couldn't be saved", "error", err.Error())
	}
	http.Redirect(w, r, "/settings#projects", http.StatusSeeOther)
}
