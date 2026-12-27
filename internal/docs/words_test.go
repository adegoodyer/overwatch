package docs

import (
	"strings"
	"testing"

	"github.com/adegoodyer/overwatch/internal/repoconfig"
)

// A table whose marks can't be read counts as nothing done, so it says why.
func TestMisread(t *testing.T) {
	v := repoconfig.DefaultVocabulary
	own := v
	own.Done, own.Todo, own.Columns.Done = "Done", "Todo", []string{"state"}
	column := v
	column.Done = "Done"
	const rows = " | Step |\n| - | - |\n| Done | a |\n| Todo | b |\n"
	for _, c := range []struct {
		name, table string
		v           repoconfig.Vocabulary
		want        string // in the warning, or "" for none
	}{
		{"an unknown column", "| State" + rows, v, "vocabulary.columns.done to [state] and vocabulary.done to \"Done\""},
		{"a known column with another word", "| Status" + rows, v, "set vocabulary.done to \"Done\""},
		{"both set", "| State" + rows, own, ""},
		{"not the first column", "| Step | State |\n| - | - |\n| a | Done |\n| b | Todo |\n", column, "set vocabulary.columns.done to [state]"},
		{"the built-in marks", "| ✓ | Step |\n| - | - |\n| ✅ | Done |\n| ⬜ Done in git | b |\n", v, ""},
		{"nothing done yet", "| State | Step |\n| - | - |\n| Todo | a |\n", v, ""},
		{"no marks at all", "| Step | Owner |\n| - | - |\n| a | sam |\n", v, ""},
	} {
		got := ""
		for _, u := range ParseRoadmap([]byte("## 1 - A\n\n"+c.table), c.v).Unreadable {
			got += u.Why
		}
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if u := ParseUAT([]byte("## 1 - A\n\n| State | # | Criterion |\n| - | - | - |\n| Done | 1.1 | a |\n"), v); len(u.Unreadable) != 1 || !strings.Contains(u.Unreadable[0].Why, "such criteria") {
		t.Errorf("criteria: %v", u.Unreadable)
	}
}
