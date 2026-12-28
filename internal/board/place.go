package board

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/adegoodyer/overwatch/internal/repos"
)

// Place is where a path on the machine is.
type Place struct {
	Project  *Project // nil when it is in no single project
	View     *View    // the project as the path's checkout has it
	Repo     string   // empty outside every repo
	Checkout string   // the worktree's name, or empty in the main checkout
}

// Place finds the project a path is in. A path can be in two repos, one inside the other as a submodule: the one where
// the project has a plan wins, then the inner one.
func (b *Board) Place(path string) Place {
	var out Place
	in := slices.DeleteFunc(slices.Clone(b.Checkouts), func(c *repos.Checkout) bool { return !within(c.Path, path) })
	slices.SortStableFunc(in, func(a, z *repos.Checkout) int { return len(z.Path) - len(a.Path) })
	for _, c := range in {
		p := b.projectAt(c, path)
		if out.Repo == "" {
			out.Repo, out.Checkout = c.Repo, c.Name
		}
		if p == nil {
			continue
		}
		v := p.Version(c.Name)
		if v == nil {
			v = p.Default()
		}
		if planned := v.Summary.StepsTotal > 0; out.Project == nil || planned {
			out = Place{Project: p, View: v, Repo: c.Repo, Checkout: c.Name}
			if planned {
				break
			}
		}
	}
	return out
}

// projectAt is the project of a checkout that holds the path or, for a path outside them all in a worktree, the only one
// the worktree changes.
func (b *Board) projectAt(c *repos.Checkout, path string) *Project {
	var best, changed *Project
	most, many := -1, 0
	for _, p := range b.Projects {
		if p.Repo != c.Repo || p.Default() == nil {
			continue
		}
		if dir := filepath.Join(c.Path, filepath.FromSlash(p.Default().Dir)); within(dir, path) && len(dir) > most {
			best, most = p, len(dir)
		}
		if c.Kind == repos.Worktree && slices.ContainsFunc(p.Worktrees, func(v *View) bool { return v.Checkout == c.Name }) {
			changed, many = p, many+1
		}
	}
	if best == nil && many == 1 {
		return changed
	}
	return best
}

func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && path != "" && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
