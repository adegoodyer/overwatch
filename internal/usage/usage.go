// Package usage works out what the weekly allowance of a Claude subscription was used for, from the figures the collector
// (plugin/claude-usage.py) writes: the allowance's percentage over time and the tokens of each chat by hour. Both the
// size of a share and the step it belongs to are estimates.
package usage

import (
	"cmp"
	"slices"
	"time"
)

const (
	week = 7 * 24 * time.Hour
	day  = 24 * time.Hour

	// waits is how long usage waits for its project to finish a step.
	waits = 7 * day
	// settled is how long after its end a week can still change: its last usage waits that long for a step.
	settled = waits + day
	// keepWeeks is about a year.
	keepWeeks = 53
	// keepChats is how many of a week's chats are kept, the heaviest first.
	keepChats = 20
	// full is how far the percentage must fall, in points, to be a reset: a reading can also be a little lower than the
	// one before without one.
	full = 3
)

// What became of the usage in a Part.
const (
	Finished  = "step"      // it belongs to a finished step
	Since     = "since"     // its project may still finish a step for it
	NoStep    = "none"      // its project finished no step within 7 days
	Other     = "other"     // no project could be found, or it is private
	Elsewhere = "elsewhere" // the allowance fell on a day with no requests on this machine
)

// Reading is what the allowance stood at.
type Reading struct {
	At   time.Time
	Used float64 // percent of the week
}

// Step is a finished step.
type Step struct {
	Project string // <repo>/<name>
	Key     string // its number or, without one, its text
	Label   string // its number; empty without one
	Text    string
	Phase   string // the phase's id
	Title   string // the phase's title
	At      time.Time
}

// Part is a share of the week's usage that is alike in every way the page groups by.
type Part struct {
	Kind    string
	Project string `json:",omitempty"`
	Phase   string `json:",omitempty"`
	Title   string `json:",omitempty"`
	Step    string `json:",omitempty"` // the step's Key
	Model   string `json:",omitempty"`
	Effort  string `json:",omitempty"`
	Agent   bool   `json:",omitempty"` // used by a subagent
	Share   float64
}

// Chat is what one chat used of the week.
type Chat struct {
	ID      string
	Name    string `json:",omitempty"`
	Private bool   `json:",omitempty"`
	Project string `json:",omitempty"` // the one it used most for
	Context int64  // the tokens it reads again on each turn, as last seen
	Share   float64
}

// Week is from one reset to the next. The shares of Parts add up to Used.
type Week struct {
	Start, Resets time.Time
	Used          float64     // percent of one week's allowance; more than 100 is possible after an early reset
	Left          float64     // percent, at the last reading
	Early         []time.Time // when an early reset was first seen
	Readings      []Reading
	Parts         []Part
	Steps         []Step // finished in this week
	Chats         []Chat // the heaviest first
	Requests      int    // how many it was worked out from
}

// row is one hour of one chat with one model.
type row struct {
	at       time.Time // the start of the hour
	chat     string
	project  string // empty when it couldn't be found or is private
	model    string
	effort   string
	agent    bool
	weight   float64
	requests int
}

// weeks groups the readings by the reset they count towards, the oldest first. A reset that moves by minutes is the same
// one, and a reading that doesn't say belongs to the reset before it says.
func weeks(readings []rawReading) []Week {
	var out []Week
	slices.SortStableFunc(readings, func(a, b rawReading) int { return a.At.Compare(b.At) })
	for _, r := range readings {
		if r.Week == nil {
			continue
		}
		last := len(out) - 1
		switch {
		case r.Resets != nil:
			resets := r.Resets.Round(time.Hour).UTC()
			if last < 0 || !out[last].Resets.Equal(resets) {
				out = append(out, Week{Start: resets.Add(-week), Resets: resets})
				last++
			}
		case last < 0 || !r.At.Before(out[last].Resets):
			continue
		}
		out[last].Readings = append(out[last].Readings, Reading{At: r.At, Used: *r.Week})
	}
	for i := 1; i < len(out); i++ { // a reset that came early and moved the date ends the week before
		before, w := &out[i-1], &out[i]
		if last := before.Readings[len(before.Readings)-1].At; last.After(w.Start) {
			w.Start = w.Readings[0].At.Truncate(time.Hour)
		}
		if before.Resets.After(w.Start) {
			before.Resets = w.Start
		}
	}
	return out
}

// AfterReset is what an early reset left used, going by the first reading after it. Most empty it, so a low reading is
// what was used since. A higher one is taken for a reset of one model's usage, which leaves the rest as it was.
func AfterReset(reading float64) float64 {
	if reading <= 20 {
		return 0
	}
	return reading
}

// work fills in a week: what the allowance fell by each day is shared out between that day's rows by weight. A day starts
// at the hour of the reset. Rows of a day without a reading join the next day that has one.
func (w *Week) work(rows []row, steps map[string][]Step, chats map[string]rawChat, now time.Time) {
	readings := map[int]float64{} // what had been used in all by the end of each day
	lastDay, top, sum := -1, 0.0, 0.0
	for _, r := range w.Readings {
		if r.Used < top-full {
			w.Early = append(w.Early, r.At)
			top = AfterReset(r.Used)
		}
		sum += max(0, r.Used-top)
		top = max(top, r.Used)
		d := max(0, int(r.At.Sub(w.Start)/day))
		readings[d] = sum
		lastDay = max(lastDay, d)
	}
	w.Left = 100 - top
	days := map[int][]row{}
	for _, r := range rows {
		if r.at.Before(w.Start) || !r.at.Before(w.Resets) {
			continue
		}
		w.Requests += r.requests
		d := int(r.at.Sub(w.Start) / day)
		for d < lastDay {
			if _, ok := readings[d]; ok {
				break
			}
			d++
		}
		days[min(d, lastDay)] = append(days[min(d, lastDay)], r) // what came after the last reading belongs with it
	}
	parts := map[Part]float64{}
	used := map[string]float64{}                // by chat
	projects := map[string]map[string]float64{} // by chat, then project
	for d := 0; d <= lastDay; d++ {
		top, ok := readings[d]
		if !ok || top <= w.Used {
			continue
		}
		rose := top - w.Used
		w.Used = top
		var total float64
		for _, r := range days[d] {
			total += r.weight
		}
		if total == 0 {
			parts[Part{Kind: Elsewhere}] += rose
			continue
		}
		for _, r := range days[d] {
			share := rose * r.weight / total
			used[r.chat] += share
			if projects[r.chat] == nil {
				projects[r.chat] = map[string]float64{}
			}
			projects[r.chat][r.project] += share
			for _, p := range belongs(r, steps[r.project], now) {
				parts[p.Part] += share * p.of
			}
		}
	}
	for p, share := range parts {
		p.Share = share
		w.Parts = append(w.Parts, p)
	}
	slices.SortFunc(w.Parts, func(a, b Part) int {
		return cmp.Or(cmp.Compare(b.Share, a.Share), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Project, b.Project), cmp.Compare(a.Step, b.Step),
			cmp.Compare(a.Model, b.Model), cmp.Compare(a.Effort, b.Effort))
	})
	for id, share := range used {
		c := Chat{ID: id, Name: chats[id].Name, Private: chats[id].Private, Context: chats[id].Context, Share: share}
		if c.Private {
			c.Name = ""
		}
		most := 0.0
		for p, s := range projects[id] {
			if s > most || (s == most && p < c.Project) {
				c.Project, most = p, s
			}
		}
		w.Chats = append(w.Chats, c)
	}
	slices.SortFunc(w.Chats, func(a, b Chat) int { return cmp.Or(cmp.Compare(b.Share, a.Share), cmp.Compare(a.ID, b.ID)) })
	w.Chats = w.Chats[:min(len(w.Chats), keepChats)]
	for _, of := range steps {
		for _, s := range of {
			if !s.At.Before(w.Start) && s.At.Before(w.Resets) {
				w.Steps = append(w.Steps, s)
			}
		}
	}
	slices.SortFunc(w.Steps, func(a, b Step) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.Project, b.Project), cmp.Compare(a.Key, b.Key))
	})
}

type split struct {
	Part
	of float64
}

// belongs finds the finished steps a row counts towards: the next one of its project within 7 days. Rows are whole hours,
// so steps finished in the same hour share equally. steps are the project's, the oldest first.
func belongs(r row, steps []Step, now time.Time) []split {
	p := Part{Project: r.project, Model: r.model, Effort: r.effort, Agent: r.agent}
	if r.project == "" {
		p.Kind = Other
		return []split{{p, 1}}
	}
	i := slices.IndexFunc(steps, func(s Step) bool { return !s.At.Before(r.at) })
	if i < 0 || steps[i].At.Sub(r.at) > waits {
		p.Kind = NoStep
		if i < 0 && now.Sub(r.at) <= waits {
			p.Kind = Since
		}
		return []split{{p, 1}}
	}
	hour := steps[i].At.Truncate(time.Hour)
	var out []split
	for _, s := range steps[i:] {
		if !s.At.Truncate(time.Hour).Equal(hour) {
			break
		}
		p.Kind, p.Phase, p.Title, p.Step = Finished, s.Phase, s.Title, s.Key
		out = append(out, split{Part: p})
	}
	for n := range out {
		out[n].of = 1 / float64(len(out))
	}
	return out
}

// recall adds the saved readings of the same week, in case the collector's file was started again.
func (w *Week) recall(saved []Week) {
	for _, s := range saved {
		if !same(s, *w) {
			continue
		}
		for _, r := range s.Readings {
			if !slices.ContainsFunc(w.Readings, func(have Reading) bool { return have.At.Equal(r.At) }) {
				w.Readings = append(w.Readings, r)
			}
		}
		slices.SortFunc(w.Readings, func(a, b Reading) int { return a.At.Compare(b.At) })
	}
}

// same tells a week by its start or its end: an early reset moves one of them.
func same(a, b Week) bool {
	return a.Start.Sub(b.Start).Abs() < time.Hour || a.Resets.Sub(b.Resets).Abs() < time.Hour
}

// daily keeps the last reading of each day, which is enough for a week that is over.
func daily(in []Reading) []Reading {
	var out []Reading
	for _, r := range in {
		if n := len(out); n > 0 && out[n-1].At.Truncate(day).Equal(r.At.Truncate(day)) {
			out[n-1] = r
			continue
		}
		out = append(out, r)
	}
	return out
}

// merge puts the weeks just worked out in place of the saved ones, the newest first. A saved week stays when it has
// settled, or when it is over and was worked out from more requests than are left: the collector's files only go back 35 days.
func merge(saved, fresh []Week, now time.Time) []Week {
	out := slices.Clone(fresh)
	for i := range out {
		if !now.Before(out[i].Resets) {
			out[i].Readings = daily(out[i].Readings)
		}
	}
	for _, s := range saved {
		i := slices.IndexFunc(out, func(w Week) bool { return same(w, s) })
		switch {
		case i < 0:
			out = append(out, s)
		case now.Sub(s.Resets) > settled || (now.After(s.Resets) && out[i].Requests < s.Requests):
			out[i] = s
		}
	}
	slices.SortFunc(out, func(a, b Week) int { return b.Start.Compare(a.Start) })
	return out[:min(len(out), keepWeeks)]
}
