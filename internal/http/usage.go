package http

import (
	"cmp"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/adegoodyer/overwatch/internal/board"
	"github.com/adegoodyer/overwatch/internal/usage"
)

// Usage is what the weekly allowance was used for.
type Usage interface {
	Current() usage.Usage
}

const (
	hourOf = time.Hour
	// heavy is the context from which a fresh chat is cheaper: Claude reads all of it again on every turn.
	heavy = 200_000
	// fewRows is how many phases show before the rest are summed up in one row, and fewChats how many chats.
	fewRows, fewChats = 12, 5
	// record is how many finished steps make a project's average worth showing.
	record = 5
	// early is how much of a week must have passed before its rate says anything about the rest.
	early = 12 * hourOf
)

// usageRow is one line of What each phase cost.
type usageRow struct {
	Name, Under string // the phase and its project
	Key         string // tells it from the others when the rows move
	URL         string
	Share       float64
	Width       string // of its bar, out of 100
	Steps       int
	last        bool     // Other and Elsewhere, whatever their size
	Before      *float64 // its share of the week before; nil when there is nothing to compare with
}

// PerStep is the share each finished step took.
func (r usageRow) PerStep() string {
	if r.Steps == 0 {
		return "-"
	}
	return shareOf(r.Share / float64(r.Steps))
}

// Change is the difference from the week before.
func (r usageRow) Change() string {
	if r.Before == nil {
		return "-"
	}
	d := r.Share - *r.Before
	switch n := strconv.FormatFloat(max(d, -d), 'f', 1, 64); {
	case n == "0.0":
		return "same"
	case d > 0:
		return "+" + n
	default:
		return "−" + n
	}
}

type usageSplit struct {
	Title string
	Rows  []usageRow
}

type usageChat struct {
	usage.Chat
	P     *board.Project
	Fresh bool // it still runs and has grown heavy
}

type usageFit struct {
	P          *board.Project
	Phase, URL string
	Steps      int
	Likely     float64
	Fits       bool
	recent     float64
}

// burndown is the chart of what is left, drawn in a box of 330 by 170.
type burndown struct {
	Line, Area, Even, Ahead string // paths
	Dots                    []burnDot
	Days                    []burnDay
	X, Y                    string // where it is now
}

type burnDot struct {
	X, Y string
	At   time.Time
	Left float64
}

type burnDay struct {
	X  string
	At time.Time
}

type usagePage struct {
	Setup    bool // there is nothing to show yet
	Missing  bool // the folder is set but can't be read
	Week     usage.Week
	Over     bool // the week has ended
	Compared bool // the week before is on record
	Newest   bool
	Last     usage.Reading
	Failed   *usage.Failed
	Headline string
	Said     []string
	By       []choice
	Weeks    []choice
	Group    string // the first column's heading
	Rows     []usageRow
	Rest     *usageRow // the rows left out
	RestN    int
	AllURL   string
	Splits   []usageSplit
	Chats    []usageChat
	Fits     []usageFit
	Left     float64
	Pace     string
	Burn     burndown
}

// usage is what the week's allowance bought.
func (s *Server) usage(w http.ResponseWriter, r *http.Request) {
	p := s.livePage("Usage")
	if s.opts.Usage == nil {
		p.Data = usagePage{Setup: true}
		s.render(w, "usage", p)
		return
	}
	u := s.opts.Usage.Current()
	if len(u.Weeks) == 0 {
		p.Data = usagePage{Setup: true, Missing: !u.Found, Failed: u.Failed}
		s.render(w, "usage", p)
		return
	}
	p.Data = s.week(r, u, s.opts.Boards.Current(), time.Now())
	s.render(w, "usage", p)
}

func (s *Server) week(r *http.Request, u usage.Usage, b *board.Board, now time.Time) usagePage {
	i := max(0, slices.IndexFunc(u.Weeks, func(w usage.Week) bool { return weekKey(w) == r.URL.Query().Get("week") }))
	wk := u.Weeks[i]
	out := usagePage{Week: wk, Newest: i == 0, Over: !now.Before(wk.Resets), Left: wk.Left}
	if n := len(wk.Readings); n > 0 {
		out.Last = wk.Readings[n-1]
	}
	if i == 0 {
		out.Failed = u.Failed
	}
	var before *usage.Week
	if i+1 < len(u.Weeks) && u.Weeks[i+1].Start.Add(8*24*hourOf).After(wk.Start) {
		before, out.Compared = &u.Weeks[i+1], true
		out.Weeks = append(out.Weeks, choice{Label: "Week before", URL: with(r, "week", weekKey(*before))})
	}
	if i > 0 {
		key := ""
		if i > 1 {
			key = weekKey(u.Weeks[i-1])
		}
		out.Weeks = append(out.Weeks, choice{Label: "Week after", URL: with(r, "week", key)})
	}

	by := r.URL.Query().Get("by")
	if by != "project" && by != "model" {
		by = "phase"
	}
	out.Group = strings.ToUpper(by[:1]) + by[1:]
	for _, k := range []string{"phase", "project", "model"} {
		value := k
		if k == "phase" {
			value = ""
		}
		out.By = append(out.By, choice{Label: "By " + k, URL: with(r, "by", value), On: k == by})
	}
	rows := usageRows(b, wk, before, by)
	out.Headline = plural(len(wk.Steps), "step", "steps") + " finished with " + percent(wk.Used) + " of " + allowance(wk)
	out.Said = said(usageRows(b, wk, before, "phase"), before)
	if len(rows) > fewRows+3 && r.URL.Query().Get("all") == "" {
		out.AllURL = with(r, "all", "1")
		// Other and Elsewhere come last and always show
		end := len(rows)
		for end > 0 && rows[end-1].last {
			end--
		}
		if end > fewRows {
			rest := usageRow{}
			for _, x := range rows[fewRows:end] {
				rest.Share += x.Share
				rest.Steps += x.Steps
			}
			out.Rest, out.RestN = &rest, end-fewRows
			rows = slices.Concat(rows[:fewRows], rows[end:])
		}
	}
	widths(rows)
	out.Rows = rows
	out.Splits = splits(wk)

	running := map[string]bool{}
	if s.opts.Sessions != nil {
		for _, one := range s.opts.Sessions.Current() {
			running[one.ID] = true
		}
	}
	for _, c := range wk.Chats[:min(len(wk.Chats), fewChats)] {
		out.Chats = append(out.Chats, usageChat{Chat: c, P: byID(b, c.Project), Fresh: running[c.ID] && c.Context > heavy})
	}
	if i == 0 && !out.Over {
		out.Fits = fits(b, u.Weeks, out.Left)
	}
	out.Burn, out.Pace = burn(wk, out.Over)
	return out
}

func weekKey(w usage.Week) string { return w.Start.UTC().Format(time.DateOnly) }

func byID(b *board.Board, id string) *board.Project {
	repo, name, _ := strings.Cut(id, "/")
	return b.Project(repo, name)
}

// phaseName is a phase as its roadmap says it.
func phaseName(id, title string) string {
	if len(id) > 4 || id == "" { // made from the heading, which the title already says
		return cmp.Or(title, "No phase")
	}
	if title == "" {
		return "Phase " + id
	}
	return "Phase " + id + " - " + title
}

// usageKey is what a part is counted under.
func usageKey(p usage.Part, by string) string {
	switch {
	case p.Kind == usage.Elsewhere:
		return "\x01elsewhere"
	case by == "model":
		return p.Model
	case p.Kind == usage.Other:
		return "\x01other"
	case by == "project":
		return p.Project
	case p.Kind == usage.Finished:
		return p.Project + "\x00" + p.Phase
	}
	return p.Project + "\x00\x00" + p.Kind
}

// usageRows adds a week's parts up, the largest first, then Other and Elsewhere.
func usageRows(b *board.Board, w usage.Week, before *usage.Week, by string) []usageRow {
	rows := map[string]*usageRow{}
	for _, p := range w.Parts {
		k := usageKey(p, by)
		r := rows[k]
		if r == nil {
			r = &usageRow{}
			rows[k] = r
			_, name, _ := strings.Cut(p.Project, "/")
			switch pr := byID(b, p.Project); {
			case p.Kind == usage.Elsewhere:
				r.Name, r.Under, r.last = "Elsewhere", "another device, on days with nothing here", true
			case by == "model":
				r.Name = modelName(p.Model)
			case p.Kind == usage.Other:
				r.Name, r.Under, r.last = "Other", "no project, or kept private", true
			default:
				if pr != nil {
					r.URL = board.PageURL(pr, pr.Default(), "")
				}
				r.Name, r.Under = name, ""
				if by == "phase" {
					r.Under = name
					switch p.Kind {
					case usage.Finished:
						r.Name = phaseName(p.Phase, p.Title)
					case usage.Since:
						r.Name = "Since the last step"
					default:
						r.Name = "No step finished"
					}
				}
			}
		}
		r.Share += p.Share
	}
	if by != "model" {
		for _, s := range w.Steps {
			k := s.Project
			if by == "phase" {
				k += "\x00" + s.Phase
			}
			if r := rows[k]; r != nil {
				r.Steps++
			}
		}
	}
	if before != nil {
		was := map[string]float64{}
		for _, p := range before.Parts {
			was[usageKey(p, by)] += p.Share
		}
		for k, r := range rows {
			if strings.Contains(k, "\x00\x00") { // both only say that no step was finished yet
				continue
			}
			v := was[k]
			r.Before = &v
		}
	}
	keys := make([]string, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, z string) int {
		if rows[a].last != rows[z].last {
			if rows[a].last {
				return 1
			}
			return -1
		}
		if rows[a].last {
			return cmp.Compare(z, a) // Other, then Elsewhere
		}
		return cmp.Or(cmp.Compare(rows[z].Share, rows[a].Share), cmp.Compare(a, z))
	})
	out := make([]usageRow, 0, len(keys))
	for _, k := range keys {
		rows[k].Key = by + " " + strings.NewReplacer("\x00", " ", "\x01", "").Replace(k)
		out = append(out, *rows[k])
	}
	return out
}

func widths(rows []usageRow) {
	most := 0.0
	for _, r := range rows {
		most = max(most, r.Share)
	}
	for i := range rows {
		if most > 0 {
			rows[i].Width = coord(max(1, 100*rows[i].Share/most))
		}
	}
}

// allowance is what the share is of. After an early reset more than one can be used in a week.
func allowance(w usage.Week) string {
	if len(w.Early) > 0 {
		return "a week's allowance"
	}
	return "the week"
}

// said is the line under the headline: which phase used the most and how the week before compares.
func said(phases []usageRow, before *usage.Week) []string {
	var out []string
	if i := slices.IndexFunc(phases, func(r usageRow) bool { return r.Steps > 0 }); i >= 0 {
		r := phases[i]
		out = append(out, "The finished steps that used the most were in "+r.Name+" of "+r.Under+": "+shareOf(r.Share)+" of the week, or "+r.PerStep()+" a step.")
	}
	if before != nil {
		out = append(out, "The week before was "+plural(len(before.Steps), "step", "steps")+" with "+percent(before.Used)+".")
	}
	return out
}

func splits(w usage.Week) []usageSplit {
	var out []usageSplit
	for _, by := range []struct {
		title string
		name  func(usage.Part) string
	}{
		{"Model", func(p usage.Part) string { return modelName(p.Model) }},
		{"Effort", func(p usage.Part) string {
			if p.Effort == "" {
				return "not known"
			}
			return p.Effort
		}},
		{"Chats", func(p usage.Part) string {
			if p.Agent {
				return "subagents"
			}
			return "main chats"
		}},
	} {
		sums := map[string]float64{}
		for _, p := range w.Parts {
			if p.Kind != usage.Elsewhere {
				sums[by.name(p)] += p.Share
			}
		}
		one := usageSplit{Title: by.title}
		for name, share := range sums {
			one.Rows = append(one.Rows, usageRow{Name: name, Share: share})
		}
		slices.SortFunc(one.Rows, func(a, z usageRow) int { return cmp.Or(cmp.Compare(z.Share, a.Share), cmp.Compare(a.Name, z.Name)) })
		widths(one.Rows)
		out = append(out, one)
	}
	return out
}

// modelName is claude-opus-5-6 as Opus 5.6. Any other name stays as it is.
func modelName(m string) string {
	rest, ok := strings.CutPrefix(m, "claude-")
	if !ok || rest == "" {
		return cmp.Or(m, "not known")
	}
	parts := strings.Split(rest, "-")
	if last := parts[len(parts)-1]; len(last) == 8 && strings.Trim(last, "0123456789") == "" { // the date it came out
		parts = parts[:len(parts)-1]
	}
	name := strings.ToUpper(parts[0][:min(1, len(parts[0]))]) + parts[0][min(1, len(parts[0])):]
	return strings.TrimSpace(name + " " + strings.Join(parts[1:], "."))
}

// fits is the next unfinished phase of each project worked on in the last two weeks, with its likely use: what the
// project's finished steps took on average times the steps left. Those that fit in what is left come first.
func fits(b *board.Board, weeks []usage.Week, left float64) []usageFit {
	share, steps, recent := map[string]float64{}, map[string]int{}, map[string]float64{}
	for i, w := range weeks {
		for _, p := range w.Parts {
			if p.Kind == usage.Finished {
				share[p.Project] += p.Share
			}
			if i < 2 {
				recent[p.Project] += p.Share
			}
		}
		for _, s := range w.Steps {
			steps[s.Project]++
		}
	}
	var out []usageFit
	for _, p := range b.Projects {
		v := p.Default()
		if v == nil || v.Summary.Next == nil || v.Summary.Stage == "retired" || recent[p.ID] == 0 || steps[p.ID] < record || share[p.ID] == 0 {
			continue
		}
		f := usageFit{P: p, Phase: phaseName(v.Summary.PhaseID, v.Summary.PhaseTitle), URL: board.PageURL(p, v, "") + "#" + v.Summary.Next.Anchor, recent: recent[p.ID]}
		for _, ph := range v.Roadmap.Phases {
			if ph.ID != v.Summary.PhaseID {
				continue
			}
			for _, s := range ph.Steps {
				if s.Open() {
					f.Steps++
				}
			}
		}
		f.Likely = share[p.ID] / float64(steps[p.ID]) * float64(f.Steps)
		f.Fits = f.Likely <= left
		out = append(out, f)
	}
	slices.SortStableFunc(out, func(a, z usageFit) int {
		if a.Fits != z.Fits {
			if a.Fits {
				return -1
			}
			return 1
		}
		return cmp.Compare(z.recent, a.recent)
	})
	return out[:min(len(out), 6)]
}

// the plot inside the burndown's box
const (
	plotLeft, plotRight, plotTop, plotBottom = 42.0, 322.0, 10.0, 144.0
)

// burn draws what is left through the week against an even pace, and says the same in words. After an early reset the
// line goes back up and the pace counts from there.
func burn(w usage.Week, over bool) (burndown, string) {
	length := w.Resets.Sub(w.Start)
	x := func(t time.Time) float64 {
		return plotLeft + (plotRight-plotLeft)*min(1, max(0, float64(t.Sub(w.Start))/float64(length)))
	}
	y := func(left float64) float64 { return plotTop + (plotBottom-plotTop)*(100-min(100, max(0, left)))/100 }
	point := func(px, py float64) string { return coord(px) + " " + coord(py) }

	var out burndown
	line := []string{point(plotLeft, plotTop)}
	from, last, used, first := w.Start, w.Start, 0.0, 0.0 // first is what was used at from
	for _, r := range w.Readings {
		if slices.ContainsFunc(w.Early, r.At.Equal) {
			line = append(line, point(x(r.At), y(100-used)))
			first = usage.AfterReset(r.Used)
			from, used = r.At, first
			line = append(line, point(x(r.At), y(100-used)))
		}
		used = max(used, r.Used) // a reading can be a little lower than the one before
		last = r.At
		line = append(line, point(x(r.At), y(100-used)))
		out.Dots = append(out.Dots, burnDot{X: coord(x(r.At)), Y: coord(y(100 - used)), At: r.At, Left: 100 - used})
	}
	out.Dots = lastOfDay(out.Dots)
	out.Even = "M" + point(x(from), y(100-first)) + "L" + point(plotRight, plotBottom)
	out.X, out.Y = coord(x(last)), coord(y(100-used))
	out.Line = "M" + strings.Join(line, "L")
	out.Area = out.Line + "L" + point(x(last), plotBottom) + "L" + point(plotLeft, plotBottom) + "Z"
	for t := w.Start; t.Before(w.Resets); t = t.Add(24 * hourOf) {
		out.Days = append(out.Days, burnDay{X: coord(x(t)), At: t})
	}

	left := 100 - used
	if over {
		return out, percent(left) + " was left when the week ended."
	}
	passed, whole := last.Sub(from), w.Resets.Sub(from)
	if passed < early {
		if from.After(w.Start) {
			return out, "The allowance was reset early, too recently for its rate to say much yet."
		}
		return out, "The week has only just begun, so its rate says little yet."
	}
	even := (100 - first) * (1 - float64(passed)/float64(whole))
	pace := points(max(left-even, even-left)) + " under an even pace"
	if left < even {
		pace = points(even-left) + " over an even pace"
	}
	if d := left - even; d < 0.5 && d > -0.5 {
		pace = "At an even pace"
	}
	if from.After(w.Start) {
		pace += " since the early reset"
	}
	end := 100 - first - (used-first)*float64(whole)/float64(passed)
	if end >= 0 {
		out.Ahead = "M" + point(x(last), y(left)) + "L" + point(plotRight, y(end))
		return out, pace + ". At this rate about " + strconv.FormatFloat(end, 'f', 0, 64) + "% will be left at the reset."
	}
	empty := from.Add(time.Duration(float64(passed) * (100 - first) / (used - first)))
	out.Ahead = "M" + point(x(last), y(left)) + "L" + point(x(empty), plotBottom)
	return out, pace + ". At this rate it runs out about " + roughly(w.Resets.Sub(empty)) + " before the reset."
}

// roughly is a length of time in hours, or in days from two.
func roughly(d time.Duration) string {
	if h := int(d.Round(hourOf) / hourOf); h < 48 {
		return plural(max(1, h), "hour", "hours")
	}
	return plural(int((d+12*hourOf)/(24*hourOf)), "day", "days")
}

// lastOfDay thins the points a pointer can stop at, which are 15 minutes apart, to one a day.
func lastOfDay(in []burnDot) []burnDot {
	var out []burnDot
	for _, d := range in {
		if n := len(out); n > 0 && out[n-1].At.Truncate(24*hourOf).Equal(d.At.Truncate(24*hourOf)) {
			out[n-1] = d
			continue
		}
		out = append(out, d)
	}
	return out
}

func coord(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }

// percent has one decimal, and none when it is a whole number.
func percent(v float64) string {
	return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0") + "%"
}

// shareOf is a percentage in a column, where every row has one decimal.
func shareOf(v float64) string {
	if v > 0 && v < 0.05 {
		return "<0.1%"
	}
	return coord(v) + "%"
}

// points is a difference between two percentages.
func points(v float64) string { return strings.TrimSuffix(percent(v), "%") + " points" }

// tokens is a number of tokens in thousands or millions.
func tokens(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%dk", n/1000)
	}
	return strconv.FormatInt(n, 10)
}

// weekday is the name of a day, which the page script puts in the reader's own time zone.
func weekday(t time.Time) template.HTML {
	u := t.UTC()
	return template.HTML(`<time data-weekday datetime="` + u.Format(time.RFC3339) + `">` + u.Format("Mon") + `</time>`) //nolint:gosec // only digits and day names
}
