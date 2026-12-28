package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adegoodyer/overwatch/internal/docs"
	"github.com/adegoodyer/overwatch/internal/repoconfig"
)

func repo(t *testing.T, name, remote string, files ...string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git to make the fixture")
	}
	dir := filepath.Join(t.TempDir(), name)
	for _, f := range files {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("# x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "trunk", dir}, {"-C", dir, "remote", "add", "origin", remote}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil { //nolint:gosec // a test's own arguments
			t.Fatalf("%v: %s", args, out)
		}
	}
	return dir
}

func load(t *testing.T, dirs ...string) (*repoconfig.Config, string, []string) {
	t.Helper()
	b, notes, err := Write(dirs)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "overwatch.yaml")
	if err := os.WriteFile(f, b, 0o600); err != nil {
		t.Fatal(err)
	}
	c, ps := repoconfig.Load(f)
	if ps != nil {
		t.Fatalf("what init wrote doesn't load: %v\n%s", ps, b)
	}
	return c, string(b), notes
}

func TestOneProject(t *testing.T) {
	c, text, _ := load(t, repo(t, "My Shop", "https://me:s3cret@github.com/me/shop.git", "README.md", "ROADMAP.md", "docs/decisions/0001-x.md", "docs/03-notes.md"))
	r := c.Repos[0]
	if r.Name != "my-shop" || r.Projects != "." || r.Docs.Roadmap != "ROADMAP.md" || r.Docs.ADRs != "docs/decisions/*.md" || r.DefaultBranch != "trunk" {
		t.Errorf("%+v", r)
	}
	if r.FileLink != "https://github.com/me/shop/blob/trunk/{path}#L{line}" || strings.Contains(text, "s3cret") {
		t.Errorf("link: %s", r.FileLink)
	}
}

func TestSeveralProjects(t *testing.T) {
	dir := repo(t, "mono", "git@gitlab.com:team/mono.git", "docs/roadmap.md", "services/a/docs/plan.md", "services/b/docs/plan.md", "services/c/TODO.md", "packages/x/README.md")
	c, _, notes := load(t, dir, dir)
	r := c.Repos[0]
	if r.Projects != "services/*" || r.Docs.Roadmap != "docs/plan.md" || !strings.HasPrefix(r.FileLink, "https://gitlab.com/team/mono/-/blob/trunk/") {
		t.Errorf("%+v", r)
	}
	if len(r.ExtraProjects) != 1 || r.ExtraProjects[0].Dir != "." || r.ExtraProjects[0].Docs.Roadmap != "docs/roadmap.md" {
		t.Errorf("the repo's own plan: %+v", r.ExtraProjects)
	}
	if len(notes) == 0 || !strings.Contains(notes[0], "c keeps its roadmap at TODO.md") {
		t.Errorf("notes: %v", notes)
	}
	if c.Repos[1].Name != "mono-2" {
		t.Errorf("two repos of one name: %s", c.Repos[1].Name)
	}
}

func TestNotARepo(t *testing.T) {
	for _, dir := range []string{t.TempDir(), "/no/such/folder"} {
		if _, _, err := Write([]string{dir}); err == nil {
			t.Errorf("%s: no error", dir)
		}
	}
}

func write(t *testing.T, dir, file, text string) {
	t.Helper()
	p := filepath.Join(dir, file)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestOtherColumnsAndWords(t *testing.T) {
	dir := repo(t, "mono", "git@example.com:x/y.git", "README.md")
	plan := "# Plan\n\n## Sprint 1\n\n| State | Ref | Task | Owner | Depends on |\n| - | - | - | - | - |\n| Done | 1.1 | skeleton | sam | |\n| In progress | 1.2 | canary | lee | 1.1 |\n| Not started | 1.3 | rollback | lee | 1.2 |\n"
	write(t, dir, "services/a/docs/PLAN.md", plan)
	write(t, dir, "services/b/docs/PLAN.md", plan)
	c, text, notes := load(t, dir)
	v := c.Vocabulary
	if v.Done != "Done" || v.Todo != "Not started" || len(notes) != 0 {
		t.Errorf("done %q, to do %q, notes %v\n%s", v.Done, v.Todo, notes, text)
	}
	r := docs.ParseRoadmap([]byte(plan), v)
	if done, all := r.Progress(); done != 1 || all != 3 || len(r.Unreadable) != 0 {
		t.Errorf("%d of %d done, %v\n%s", done, all, r.Unreadable, text)
	}
	if s := r.Phases[0].Steps[1]; s.ID != "1.2" || len(s.Needs) != 1 {
		t.Errorf("%+v", s)
	}

	// a second repo with the built-in marks keeps them, and says so
	other := repo(t, "other", "git@example.com:x/z.git", "README.md")
	write(t, other, "ROADMAP.md", "# R\n\n## 1 - A\n\n| ✓ | Step |\n| - | - |\n| ✅ | x |\n")
	if c, _, notes := load(t, dir, other); c.Vocabulary.Done != "✅" || len(notes) != 1 {
		t.Errorf("done %q, notes %v", c.Vocabulary.Done, notes)
	}
}

func TestAFolderForEachFeature(t *testing.T) {
	dir := repo(t, "portal", "git@example.com:x/y.git", "README.md", "specs/001-login/spec.md", "specs/001-login/plan.md", "specs/001-login/data-model.md")
	write(t, dir, "specs/001-login/tasks.md", "# Tasks\n\n## Phase 1: Setup\n- [x] T001 Create the project\n- [ ] T002 Lint\n")
	c, text, _ := load(t, dir)
	r := c.Repos[0]
	if r.Projects != "specs/*" || r.Docs.Roadmap != "tasks.md" || r.Docs.Spec != "spec.md" || r.Docs.DataModel != "data-model.md" {
		t.Errorf("%s", text)
	}
}

func TestARoadmapInAnUnusualPlace(t *testing.T) {
	dir := repo(t, "portal", "git@example.com:x/y.git", "README.md", "notes/team/plan.md")
	write(t, dir, "notes/team/roadmap.md", "# R\n\n- [ ] one\n")
	if _, _, notes := load(t, dir); len(notes) != 1 || !strings.Contains(notes[0], "notes/team/roadmap.md") || strings.Contains(notes[0], "plan.md") {
		t.Errorf("%v", notes)
	}
}
