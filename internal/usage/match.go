package usage

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/adegoodyer/overwatch/internal/board"
	"github.com/adegoodyer/overwatch/internal/docs"
)

// rows reads the days that changed and gives every day's rows, the oldest first. folders gains what it learns about where
// folders are and loses the folders that no file mentions any more.
func (r *Reader) rows(b *board.Board, seen map[string]stamp, folders map[string]string) ([]row, error) {
	files := map[string]file{}
	var out []row
	for _, name := range slices.Sorted(maps.Keys(seen)) {
		date, err := time.Parse("2006-01-02.json", name)
		if err != nil {
			continue
		}
		f, ok := r.files[name]
		if !ok || f.stamp != seen[name] {
			var raw struct {
				Rows []rawRow `json:"rows"`
			}
			if err := load(filepath.Join(r.dir, name), &raw); err != nil {
				return nil, err
			}
			f = file{stamp: seen[name]}
			places := map[string]string{}
			for _, one := range raw.Rows {
				hour, err := time.Parse("15", one.Hour)
				if err != nil {
					continue
				}
				x := row{at: date.Add(time.Duration(hour.Hour()) * time.Hour), chat: one.Session, model: one.Model, effort: one.Effort,
					agent: one.Agent, weight: one.weight(), requests: one.Requests}
				if !one.Private {
					x.project = projectOf(b, one, places, folders)
				}
				f.rows = append(f.rows, x)
			}
		}
		files[name] = f
		out = append(out, f.rows...)
	}
	r.files = files
	return out, nil
}

// projectOf is the project of the folder a request ran in or, when that names no single one, of the files its chat last
// touched. places are the folders already looked up on this board.
func projectOf(b *board.Board, one rawRow, places, folders map[string]string) string {
	look := func(folder string) string {
		id, ok := places[folder]
		if !ok {
			id = locate(b, folder, folders)
			places[folder] = id
		}
		return id
	}
	if id := look(one.Folder); id != "" {
		return id
	}
	for _, t := range slices.Backward(one.Touched) {
		if id := look(t); id != "" {
			return id
		}
	}
	return ""
}

// locate finds a folder's project. Worktrees are removed when their work is done, so a folder that is in no project now
// is in the one it was found in before or else in the one whose directory its path names.
func locate(b *board.Board, folder string, folders map[string]string) string {
	if folder == "" {
		return ""
	}
	at := b.Place(folder)
	if at.Project != nil {
		folders[folder] = at.Project.ID
		return at.Project.ID
	}
	if id := folders[folder]; id != "" {
		return id
	}
	if at.Repo == "" {
		return ""
	}
	var id string
	longest := 0
	for _, p := range b.Projects {
		v := p.Default()
		if p.Repo != at.Repo || v == nil || v.Dir == "" || v.Dir == "." || len(v.Dir) <= longest {
			continue
		}
		if strings.Contains(filepath.ToSlash(folder)+"/", "/"+v.Dir+"/") {
			id, longest = p.ID, len(v.Dir)
		}
	}
	return id
}

// finished brings the finished steps up to date with the board. The activity says when a step was ticked; one ticked
// while Overwatch wasn't running counts from the end of the day its roadmap gives. A step that is open again no longer
// counts, but one that disappears from its roadmap does.
func finished(known []Step, b *board.Board, events []board.Event, now time.Time) []Step {
	type key struct{ project, step string }
	have := map[key]Step{}
	for _, s := range known {
		if now.Sub(s.At) < keepWeeks*week {
			have[key{s.Project, s.Key}] = s
		}
	}
	for _, p := range b.Projects {
		views := slices.Clone(p.Worktrees)
		if p.Main != nil {
			views = append(views, p.Main) // last, so its words win
		}
		done, open := map[string]docs.Step{}, map[string]bool{}
		phases := map[string]docs.Phase{}
		for _, v := range views {
			for _, ph := range v.Roadmap.Phases {
				for _, s := range ph.Steps {
					k := cmp.Or(s.Label(), s.Text)
					if s.Done && !s.Skipped {
						done[k], phases[k] = s, ph
					} else {
						open[k] = true
					}
				}
			}
		}
		for k := range open {
			if _, ok := done[k]; !ok {
				delete(have, key{p.ID, k})
			}
		}
		for k, s := range done {
			one, ok := have[key{p.ID, k}]
			if !ok {
				if one.At, ok = ticked(p, s, events, now); !ok {
					continue
				}
			}
			one.Project, one.Key, one.Label, one.Text = p.ID, k, s.Label(), s.Text
			one.Phase, one.Title = phases[k].ID, phases[k].Title
			have[key{p.ID, k}] = one
		}
	}
	return slices.SortedFunc(maps.Values(have), func(a, b Step) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.Project, b.Project), cmp.Compare(a.Key, b.Key))
	})
}

// ticked is when a step was finished, and false when nothing says or it was too long ago to have usage. A tick made in a
// worktree is told again when it is merged, so the first since the step was last open counts.
func ticked(p *board.Project, s docs.Step, events []board.Event, now time.Time) (time.Time, bool) {
	var at time.Time
	for _, e := range slices.Backward(events) { // the oldest first
		if e.Project != p.Name || e.Repo != p.Repo {
			continue
		}
		switch e.StepTold(s) {
		case "done":
			if at.IsZero() {
				at = e.Time
			}
		case "reopened":
			at = time.Time{}
		}
	}
	if at.IsZero() {
		date, err := time.ParseInLocation(time.DateOnly, s.Date, time.Local)
		if err != nil || date.After(now) {
			return time.Time{}, false
		}
		at = date.AddDate(0, 0, 1).Add(-time.Second)
		if at.After(now) {
			at = now
		}
	}
	return at.UTC().Truncate(time.Second), now.Sub(at) < recent
}
