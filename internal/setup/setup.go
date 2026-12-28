// Package setup looks at a repo nobody has described yet and works out the overwatch.yaml that reads it: where its
// projects and docs are, what its tables call things and where it is hosted. It goes by the names of files and opens only
// the plans it found. It only reads: overwatch init prints what it finds, for a person to correct.
package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"gopkg.in/yaml.v3"

	"github.com/adegoodyer/overwatch/internal/docs"
	"github.com/adegoodyer/overwatch/internal/repoconfig"
)

// kinds are the docs looked for, each by the words its file name holds. A folder's number, as in 03-roadmap.md, doesn't
// matter, nor does upper or lower case.
var kinds = []struct {
	key   string
	names *regexp.Regexp
}{
	{"spec", regexp.MustCompile(`^(?:\d+[-_ ]*)?(?:specifications?|specs?|requirements|prd|design)\.md$`)},
	{"uat", regexp.MustCompile(`^(?:\d+[-_ ]*)?(?:(?:user[-_ ]*)?acceptance(?:[-_ ]*(?:tests?|criteria))?|uat|test[-_ ]*plan)\.md$`)},
	{"roadmap", regexp.MustCompile(`^(?:\d+[-_ ]*)?(?:(?:project|product)[-_ ]*)?(?:roadmap|plan|milestones|todo|tasks|backlog)\.md$`)},
	{"runbook", regexp.MustCompile(`^(?:\d+[-_ ]*)?(?:runbook|operations|operating)\.md$`)},
	{"data_model", regexp.MustCompile(`^(?:\d+[-_ ]*)?(?:data|domain)[-_ ]*model\.md$`)},
}

// docDirs are the folders a project's docs are looked for in, the likeliest first.
var docDirs = []string{"docs", "doc", ".", "planning"}

var recordDirs = []string{"docs/adr", "docs/adrs", "docs/decisions", "docs/architecture/decisions", "docs/architecture-decisions",
	"doc/adr", "doc/adrs", "doc/decisions", "doc/architecture/decisions", "adr", "adrs", "decisions"}

// projectGlobs are the folders a repo of several projects usually keeps them in.
var projectGlobs = []string{"apps/*", "projects/*", "packages/*", "services/*", "libs/*", "modules/*", "crates/*",
	"specs/*", ".specify/specs/*", ".kiro/specs/*", "openspec/changes/*"} // a folder for each feature

// Find is the docs a project has that overwatch can read, by kind and relative to it. A README is left out: every project
// has one, so it says nothing about where the plan is.
func Find(project string) map[string]string {
	out := map[string]string{}
	for _, dir := range docDirs {
		entries, err := os.ReadDir(filepath.Join(project, filepath.FromSlash(dir)))
		if err != nil {
			continue
		}
		for _, k := range kinds {
			if out[k.key] != "" {
				continue
			}
			for _, e := range entries {
				if !e.Type().IsRegular() || !k.names.MatchString(strings.ToLower(e.Name())) {
					continue
				}
				if out[k.key] == "" {
					out[k.key] = path.Join(dir, e.Name())
				}
				// of a plan.md and a tasks.md, the roadmap is the one with steps in it
				if k.key != "roadmap" || steps(filepath.Join(project, filepath.FromSlash(dir), e.Name())) {
					out[k.key] = path.Join(dir, e.Name())
					break
				}
			}
		}
	}
	for _, dir := range recordDirs {
		if m, _ := filepath.Glob(filepath.Join(project, filepath.FromSlash(dir), "*.md")); len(m) > 0 {
			out["adrs"] = dir + "/*.md"
			break
		}
	}
	return out
}

const biggest = 5 << 20 // as much of a plan as is worth opening

func open(file string) []byte {
	if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() || info.Size() > biggest {
		return nil
	}
	b, _ := os.ReadFile(file) //nolint:gosec // a plan in the repo init was given
	return b
}

func steps(file string) bool {
	src := open(file)
	w := docs.Suggest(src, false)
	return len(w.Columns.Step) > 0 || len(docs.ParseRoadmap(src, repoconfig.DefaultVocabulary).Phases) > 0
}

// strays are the files that look like a roadmap in a folder nobody would look in, for a person to choose from.
func strays(root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // a folder that can't be read has nothing to offer
		}
		rel, _ := filepath.Rel(root, p)
		if e.IsDir() {
			if rel != "." && (strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" || e.Name() == "vendor" || strings.Count(filepath.ToSlash(rel), "/") > 2) {
				return fs.SkipDir
			}
			return nil
		}
		if kinds[2].names.MatchString(strings.ToLower(e.Name())) && steps(p) {
			out = append(out, filepath.ToSlash(rel))
		}
		if len(out) == 3 {
			return fs.SkipAll
		}
		return nil
	})
	return out
}

// words gathers what the plans call things. They hold for every repo in the file.
type words struct {
	columns repoconfig.Columns
	marks   bool
	done    map[string]int
	todo    map[string]int
}

func (w *words) read(project string, found map[string]string) {
	for _, kind := range []string{"roadmap", "uat"} {
		if found[kind] == "" {
			continue
		}
		s := docs.Suggest(open(filepath.Join(project, filepath.FromSlash(found[kind]))), kind == "uat")
		for _, c := range []struct{ to, from *[]string }{{&w.columns.ID, &s.Columns.ID}, {&w.columns.Done, &s.Columns.Done}, {&w.columns.Step, &s.Columns.Step},
			{&w.columns.Criterion, &s.Columns.Criterion}, {&w.columns.Needs, &s.Columns.Needs}} {
			for _, n := range *c.from {
				if !slices.Contains(*c.to, n) {
					*c.to = append(*c.to, n)
				}
			}
		}
		w.marks = w.marks || s.Marks
		if s.Done != "" {
			w.done[s.Done]++
		}
		if s.Todo != "" {
			w.todo[s.Todo]++
		}
	}
}

func most(of map[string]int) string {
	best := ""
	for word, n := range of {
		if best == "" || n > of[best] || n == of[best] && word < best {
			best = word
		}
	}
	return best
}

type outWords struct {
	Columns map[string][]string `yaml:"columns,omitempty"`
	Done    string              `yaml:"done,omitempty"`
	Todo    string              `yaml:"todo,omitempty"`
}

// out is what goes in the file, or nil when the built-in words do.
func (w *words) out() (*outWords, []string) {
	o := outWords{Columns: map[string][]string{}}
	for key, names := range map[string][]string{"id": w.columns.ID, "done": w.columns.Done, "step": w.columns.Step, "criterion": w.columns.Criterion, "needs": w.columns.Needs} {
		if len(names) > 0 {
			o.Columns[key] = names
		}
	}
	var notes []string
	if done := most(w.done); done != "" {
		if w.marks {
			notes = append(notes, fmt.Sprintf("some plans mark what is done with ✅ and others with %q. One file can have only one mark, so vocabulary.done is left at ✅", done))
		} else {
			o.Done, o.Todo = done, most(w.todo)
			if len(w.done) > 1 {
				notes = append(notes, fmt.Sprintf("the plans use more than one word for done. vocabulary.done is set to %q, the most common one", done))
			}
		}
	}
	if len(o.Columns) == 0 && o.Done == "" {
		return nil, notes
	}
	return &o, notes
}

// the file as init writes it: only what differs from the defaults
type outRepo struct {
	Name          string            `yaml:"name"`
	Path          string            `yaml:"path"`
	DefaultBranch string            `yaml:"default_branch"`
	Projects      string            `yaml:"projects"`
	Docs          map[string]string `yaml:"docs,omitempty"`
	ExtraProjects []outExtra        `yaml:"extra_projects,omitempty"`
	Links         map[string]string `yaml:"links,omitempty"`
}

type outExtra struct {
	Name string            `yaml:"name"`
	Dir  string            `yaml:"dir"`
	Docs map[string]string `yaml:"docs,omitempty"`
}

const header = `# Overwatch's config, written by overwatch init from what it found in each repo. Read it through, then run
# overwatch check <this file>, which lists what it reads from every project.
# Every setting: https://github.com/adegoodyer/overwatch/blob/master/schema/overwatch.schema.json
`

// Write makes the config for repos and returns it with notes on what a person should look at.
func Write(dirs []string) ([]byte, []string, error) {
	var out struct {
		Repos      []outRepo `yaml:"repos"`
		Vocabulary *outWords `yaml:"vocabulary,omitempty"`
	}
	said := words{done: map[string]int{}, todo: map[string]int{}}
	var notes []string
	taken := map[string]bool{}
	for _, dir := range dirs {
		r, about, err := look(dir, &said)
		if err != nil {
			return nil, nil, err
		}
		for n, base := 2, r.Name; taken[r.Name]; n++ {
			r.Name = fmt.Sprintf("%s-%d", base[:min(len(base), 36)], n)
		}
		taken[r.Name] = true
		out.Repos, notes = append(out.Repos, r), append(notes, about...)
	}
	v, about := said.out()
	out.Vocabulary, notes = v, append(notes, about...)
	b := strings.Builder{}
	b.WriteString(header)
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(out); err != nil {
		return nil, nil, err
	}
	return []byte(b.String()), notes, nil
}

func look(dir string, said *words) (outRepo, []string, error) {
	full, err := filepath.Abs(dir)
	if err != nil {
		return outRepo{}, nil, err
	}
	if _, err := os.Stat(full); errors.Is(err, fs.ErrNotExist) {
		return outRepo{}, nil, fmt.Errorf("%s: no such folder", dir)
	}
	gr, err := git.PlainOpenWithOptions(full, &git.PlainOpenOptions{EnableDotGitCommonDir: true})
	if err != nil {
		return outRepo{}, nil, fmt.Errorf("%s: not the top folder of a git repo (%w)", dir, err)
	}
	r := outRepo{Name: name(filepath.Base(full)), Path: filepath.ToSlash(full), DefaultBranch: defaultBranch(gr)}
	var notes []string
	if link := fileLink(gr, r.DefaultBranch); link != "" {
		r.Links = map[string]string{"file": link}
	}

	root := Find(full)
	said.read(full, root)
	var best []string // the projects in the glob that has the most with a plan
	for _, g := range projectGlobs {
		var with []string
		matches, _ := filepath.Glob(filepath.Join(full, filepath.FromSlash(g)))
		for _, m := range matches {
			if b := filepath.Base(m); !strings.HasPrefix(b, ".") && !strings.HasPrefix(b, "_") && len(Find(m)) > 0 {
				with = append(with, m)
			}
		}
		if len(with) > len(best) {
			best, r.Projects = with, g
		}
	}
	if len(best) == 0 {
		r.Projects, r.Docs = ".", over(root)
		if root["roadmap"] == "" {
			if at := strays(full); len(at) > 0 {
				notes = append(notes, fmt.Sprintf("%s: no roadmap in the usual places, but %s has steps in it. To use one, set docs.roadmap to it", r.Name, strings.Join(at, " and ")))
				return r, notes, nil
			}
		}
		if len(root) == 0 {
			notes = append(notes, r.Name+": no roadmap, specification, acceptance tests or decision records found. If they are there under other names, add them under docs")
		}
		return r, notes, nil
	}
	r.Docs = over(common(best))
	for _, m := range best {
		has := Find(m)
		said.read(m, has)
		for kind, at := range has {
			if want := pick(r.Docs, kind); want != at {
				notes = append(notes, fmt.Sprintf("%s: %s keeps its %s at %s, not %s like the others. Give it an entry of its own under extra_projects, or rename the file", r.Name, filepath.Base(m), kind, at, want))
			}
		}
	}
	sort.Strings(notes)
	if len(root) > 0 && !taken(best, r.Name) {
		docs := map[string]string{}
		for kind, at := range root {
			if pick(r.Docs, kind) != at {
				docs[kind] = at
			}
		}
		r.ExtraProjects = []outExtra{{Name: r.Name, Dir: ".", Docs: docs}}
	}
	return r, notes, nil
}

func taken(projects []string, name string) bool {
	return slices.ContainsFunc(projects, func(p string) bool { return filepath.Base(p) == name })
}

// common is where most of the projects keep each kind of doc.
func common(projects []string) map[string]string {
	count := map[string]map[string]int{}
	for _, p := range projects {
		for kind, at := range Find(p) {
			if count[kind] == nil {
				count[kind] = map[string]int{}
			}
			count[kind][at]++
		}
	}
	out := map[string]string{}
	for kind, places := range count {
		for at, n := range places {
			if best := out[kind]; best == "" || n > places[best] || n == places[best] && at < best {
				out[kind] = at
			}
		}
	}
	return out
}

func fallback(kind string) string {
	d := repoconfig.DefaultDocs
	return map[string]string{"data_model": d.DataModel, "spec": d.Spec, "uat": d.UAT, "roadmap": d.Roadmap, "adrs": d.ADRs, "runbook": d.Runbook}[kind]
}

func pick(docs map[string]string, kind string) string {
	if at := docs[kind]; at != "" {
		return at
	}
	return fallback(kind)
}

// over keeps the docs that aren't where overwatch looks by itself.
func over(found map[string]string) map[string]string {
	out := map[string]string{}
	for kind, at := range found {
		if at != fallback(kind) {
			out[kind] = at
		}
	}
	return out
}

var notInName = regexp.MustCompile(`[^a-z0-9]+`)

func name(base string) string {
	n := strings.Trim(notInName.ReplaceAllString(strings.ToLower(base), "-"), "-")
	if n = strings.TrimRight(n[:min(len(n), 40)], "-"); n == "" {
		return "repo"
	}
	return n
}

// defaultBranch is the one the remote says, else main or master, else the one checked out.
func defaultBranch(gr *git.Repository) string {
	if ref, err := gr.Reference(plumbing.NewRemoteHEADReferenceName("origin"), false); err == nil && ref.Type() == plumbing.SymbolicReference {
		if b := strings.TrimPrefix(ref.Target().String(), "refs/remotes/origin/"); b != "" {
			return b
		}
	}
	for _, b := range []string{"main", "master"} {
		if _, err := gr.Reference(plumbing.NewBranchReferenceName(b), true); err == nil {
			return b
		}
	}
	if ref, err := gr.Reference(plumbing.HEAD, false); err == nil && ref.Target().IsBranch() {
		return ref.Target().Short()
	}
	return "main"
}

var scpLike = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):([^/].*)$`)

// fileLink is the address of a file on the site origin is hosted at, for the sites whose addresses are known. A name or
// token written into the remote's URL isn't copied.
func fileLink(gr *git.Repository, branch string) string {
	remote, err := gr.Remote("origin")
	if err != nil || len(remote.Config().URLs) == 0 {
		return ""
	}
	raw := remote.Config().URLs[0]
	var host, at string
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		host, at = u.Hostname(), u.Path
	} else if m := scpLike.FindStringSubmatch(raw); m != nil {
		host, at = m[1], m[2]
	}
	at = strings.TrimSuffix(strings.Trim(at, "/"), ".git")
	if host == "" || at == "" {
		return ""
	}
	base := "https://" + host + "/" + at
	switch repoconfig.HostLabel(base) {
	case "GitHub":
		return base + "/blob/" + branch + "/{path}#L{line}"
	case "GitLab":
		return base + "/-/blob/" + branch + "/{path}#L{line}"
	case "Bitbucket":
		return base + "/src/" + branch + "/{path}#lines-{line}"
	case "Codeberg":
		return base + "/src/branch/" + branch + "/{path}#L{line}"
	}
	return ""
}
