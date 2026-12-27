package http

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// UAT 4.39, 4.43: a starred project is first in every list, until Settings says otherwise.
func TestStars(t *testing.T) {
	_, root := pagesServer(t)
	writeTo(t, filepath.Join(root, "apps/alerts/README.md"), "# alerts\n\nStatus: **live** - since May\n")
	writeTo(t, filepath.Join(root, "apps/alerts/docs/03-roadmap.md"), "# Roadmap\n\n## Phase 1 - Rules\n\n- [ ] **you - page on a full disk**\n- [ ] page on a slow query\n")
	s, _ := pagesServerAt(t, root)
	s.opts.Yours = "you"
	post := func(path, csrf, more string) int {
		r := httptest.NewRequest("POST", "http://localhost:8686"+path, strings.NewReader("csrf="+csrf+"&"+more))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "http://localhost:8686")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w.Code
	}
	first := func(when, want string) {
		t.Helper()
		for _, path := range []string{"/projects", "/roadmaps", "/phases", "/settings"} {
			page := get(t, s, "localhost:8686", path).Body.String()
			page = page[strings.Index(page, "<main"):]
			if i := strings.Index(page, "<table"); path == "/projects" && i > 0 { // past the latest change, which is about any project
				page = page[i:]
			}
			a, l := strings.Index(page, "/p/example/alerts"), strings.Index(page, "/p/example/ledger")
			if path == "/roadmaps" {
				a, l = strings.Index(page, "/roadmaps/example/alerts"), strings.Index(page, "/roadmaps/example/ledger")
			}
			if path == "/settings" { // to find one there, they stay in alphabetical order
				l = max(l, a+1)
				if want == "ledger" {
					continue
				}
			}
			if a < 0 || l < 0 || (a < l) != (want == "alerts") {
				t.Errorf("%s, %s: alerts at %d, ledger at %d", when, path, a, l)
			}
		}
	}
	first("no stars", "alerts")
	if a, b, c := post("/p/example/ledger/star", "wrong", "on=1"), post("/p/example/nothing/star", s.csrf, "on=1"), post("/p/example/ledger/star", s.csrf, "on=1"); a != 403 || b != 404 || c != 303 {
		t.Errorf("a wrong form %d, no such project %d, a star %d", a, b, c)
	}
	first("ledger starred", "ledger")
	contains(t, "the project", get(t, s, "localhost:8686", "/p/example/ledger").Body.String(), `aria-pressed="true" aria-label="Star ledger"`)
	contains(t, "activity's filter", get(t, s, "localhost:8686", "/activity?project=/starred").Body.String(), "No changes match these filters.")
	if a, b := post("/settings/stars", s.csrf, "first=maybe"), post("/settings/stars", s.csrf, "first=off"); a != 400 || b != 303 {
		t.Errorf("no such choice %d, off %d", a, b)
	}
	first("switched off", "alerts")
}
