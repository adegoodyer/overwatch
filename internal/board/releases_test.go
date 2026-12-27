package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adegoodyer/overwatch/internal/repoconfig"
)

const changelog = "# Changelog\n\n## [Unreleased]\n\n### Added\n- a search box\n\n## [v0.1.0] - 2027-01-09\n\n### Added\n- the [first page](docs/03-roadmap.md)\n\n### Fixed\n- a typo\n"

func TestReleases(t *testing.T) {
	r, cfg := newRepo(t)
	cfg.Repos[0].FileLink = "https://example.com/blob/{path}#L{line}"
	r.write("apps/ledger/CHANGELOG.md", changelog)
	l := start(t, cfg, 0, nil)
	v := l.Current().Project("example", "ledger").Main
	if v.Unreleased == nil || v.Unreleased.Changes != 1 || len(v.Releases) != 1 {
		t.Fatalf("read %+v and %+v", v.Unreleased, v.Releases)
	}
	got := v.Latest()
	if got.Version != "v0.1.0" || got.Changes != 2 || got.URL != "https://example.com/blob/apps/ledger/CHANGELOG.md#L8" {
		t.Errorf("latest: %+v", got)
	}
	if !strings.Contains(got.HTML, `href="/p/example/ledger/doc/roadmap"`) || strings.Contains(got.HTML, " id=") {
		t.Errorf("its text: %s", got.HTML)
	}
	if v.Doc("changelog") != nil || len(v.Findings) != 0 && strings.Contains(v.Findings[0].Text, "CHANGELOG") {
		t.Error("the changelog is a doc as well")
	}
	// a change waiting for the next release isn't news, and a release is
	r.write("apps/ledger/CHANGELOG.md", strings.Replace(changelog, "## [Unreleased]\n", "## [Unreleased]\n\n## [v0.2.0] - 2027-01-16\n", 1))
	if e, _ := event(t, l, "release", MainCheckout, "v0.2.0 released"); e.URL != "/p/example/ledger/releases" {
		t.Errorf("event: %+v", e)
	}
	if v := l.Current().Project("example", "ledger").Main; v.Unreleased != nil || len(v.Releases) != 2 {
		t.Errorf("after the release: %+v %+v", v.Unreleased, v.Releases)
	}
}

// A project's code can be in a repo of its own, a submodule, with the changelog beside it: a project of the glob is given
// that layout, stays one project, and nothing links to a place this repo doesn't have.
func TestReleasesFromASubmodule(t *testing.T) {
	r, cfg := newRepo(t)
	cfg.Repos[0].FileLink = "https://example.com/blob/{path}#L{line}"
	layout := repoconfig.DefaultDocs
	layout.Changelog = "src/CHANGELOG.md"
	cfg.Repos[0].ExtraProjects = []repoconfig.ExtraProject{{Name: "ledger", Dir: "apps/ledger", Docs: layout}}
	r.write("apps/ledger/src/CHANGELOG.md", changelog)
	if err := os.WriteFile(filepath.Join(r.root, "apps/ledger/src/.git"), []byte("gitdir: elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	b := Build(cfg)
	if len(b.Projects) != 1 {
		t.Fatalf("%d projects", len(b.Projects))
	}
	if x := b.Projects[0].Main.Latest(); x == nil || x.Version != "v0.1.0" || x.URL != "" {
		t.Errorf("latest: %+v", x)
	}
}
