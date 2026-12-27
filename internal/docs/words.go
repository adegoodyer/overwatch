package docs

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/adegoodyer/overwatch/internal/repoconfig"
)

// The words people put in a table for how far a row has got. Only what a cell starts with counts: "Done (v1.2)".
var (
	doneWord  = regexp.MustCompile(`(?i)^(?:done|completed?|finished|shipped|closed|merged)\b|^(?:✔|☑|✓|\[x\]|x$)`)
	todoWord  = regexp.MustCompile(`(?i)^(?:to[ -]?do|open|planned|pending|not (?:started|done)|incomplete|backlog)\b|^(?:☐|\[ \])`)
	otherWord = regexp.MustCompile(`(?i)^(?:in[ -]progress|in[ -]review|doing|wip|started|ongoing|active|blocked|on hold|waiting|later|cancell?ed|dropped|skipped|superseded|withdrawn|n/a|➖|-$)`)
)

// Names a column often has instead of the built-in one, the likeliest first.
var (
	stepNames      = []string{"task", "tasks", "item", "work item", "deliverable", "milestone", "action", "activity", "feature", "story", "work", "title", "description"}
	criterionNames = []string{"acceptance criterion", "acceptance criteria", "criteria", "requirement", "test", "test case", "scenario", "check", "expected result"}
	idNames        = []string{"id", "no", "no.", "nr", "number", "ref", "key", "step id", "task id"}
	needsNames     = []string{"depends on", "dependencies", "depends", "dependency", "blocked by", "requires", "after"}
)

// states is the column whose cells all say how far a row has got, or -1.
func (t table) states() int {
	for i := range t.Header {
		said, all := 0, true
		for _, row := range t.Rows {
			c := plain(row.cell(i))
			if c == "" {
				continue
			}
			said++
			if !doneWord.MatchString(c) && !todoWord.MatchString(c) && !otherWord.MatchString(c) && !strings.ContainsAny(c, "✅⬜") {
				all = false
				break
			}
		}
		if all && said > 0 {
			return i
		}
	}
	return -1
}

// misread explains a table with rows that say they are done in a way the vocabulary doesn't have, so that they count as
// still to do. tick is the column the marks were read from, and named whether that is by its name.
func (t table) misread(tick int, named bool, what string, v repoconfig.Vocabulary) []Unreadable {
	at := tick
	if !named {
		if slices.ContainsFunc(t.Rows, func(r row) bool { return ticked(r.cell(tick), v) || unticked(r.cell(tick), v) }) {
			return nil
		}
		if at = t.states(); at < 0 {
			return nil
		}
	}
	for _, row := range t.Rows {
		cell := row.cell(at)
		word := doneWord.FindString(plain(cell))
		read := ticked(cell, v)
		if word == "" || unticked(cell, v) || notApplicable(cell) || read && at == tick {
			continue
		}
		var set []string
		if !named {
			set = append(set, "vocabulary.columns.done to ["+t.Header[at]+"]")
		}
		if !read {
			set = append(set, "vocabulary.done to "+strconv.Quote(word))
		}
		return []Unreadable{{Line: row.Line, Why: strconv.Quote(word) + " in the column " + strconv.Quote(t.Header[at]) + " isn't read as done, so such " + what + " count as still to do: set " + strings.Join(set, " and ")}}
	}
	return nil
}

// Words are the names and marks a doc uses that Overwatch doesn't know by itself.
type Words struct {
	Columns    repoconfig.Columns
	Done, Todo string // in place of ✅ and ⬜
	Marks      bool   // it uses ✅ or ⬜
}

// Suggest looks in a roadmap, or in acceptance tests, for a table in the layout Overwatch reads but with other names.
func Suggest(src []byte, uat bool) Words {
	v := repoconfig.DefaultVocabulary
	p := parse(src)
	var w Words
	builtIn, others := []string{"step"}, stepNames
	if uat {
		builtIn, others = []string{"criterion", "case"}, criterionNames
	}
	known := slices.ContainsFunc(p.tables, func(t table) bool { return t.named(builtIn) >= 0 })
	for _, t := range p.tables {
		at := t.states()
		text := t.named(builtIn)
		if !known && len(p.boxes) == 0 && at >= 0 {
			for _, n := range others {
				if text = t.named([]string{n}); text >= 0 {
					break
				}
			}
		}
		if text < 0 {
			continue
		}
		own := func(col int, to *[]string) {
			if col >= 0 && !slices.Contains(*to, t.Header[col]) {
				*to = append(*to, t.Header[col])
			}
		}
		if t.named(builtIn) < 0 {
			if uat {
				own(text, &w.Columns.Criterion)
			} else {
				own(text, &w.Columns.Step)
			}
		}
		if t.named([]string{"#"}) < 0 {
			own(t.named(idNames), &w.Columns.ID)
		}
		if !uat && t.named([]string{"needs"}) < 0 {
			own(t.named(needsNames), &w.Columns.Needs)
		}
		if named := t.named(doneNames); named >= 0 {
			at = named
		} else if at > 0 || at == 0 && t.Header[0] != "" {
			own(at, &w.Columns.Done)
		}
		if at < 0 {
			continue
		}
		for _, row := range t.Rows {
			cell := row.cell(at)
			if ticked(cell, v) || unticked(cell, v) {
				w.Marks = true
				continue
			}
			c := plain(cell)
			if word := doneWord.FindString(c); w.Done == "" && len(word) > 1 { // an x is in too many words
				w.Done = word
			}
			if word := todoWord.FindString(c); w.Todo == "" {
				w.Todo = word
			}
		}
	}
	return w
}
