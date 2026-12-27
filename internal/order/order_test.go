package order

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTheOrderOutlivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "order.json")
	s := &Store{}
	if err := s.Remember(path); err != nil {
		t.Fatal(err)
	}
	if s.By() != Finish {
		t.Errorf("sorted by %q to begin with", s.By())
	}
	listed := []string{"a", "b", "c"}
	for _, err := range []error{s.Pin("b", true, listed), s.Pin("a", true, listed), s.Pin("c", true, listed), s.Pin("a", false, listed), s.Sort(Kind)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	again := &Store{}
	if err := again.Remember(path); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(again.Pinned(), " "); got != "b c" || again.By() != Kind {
		t.Errorf("after a restart: %q sorted by %q", got, again.By())
	}
	if err := again.Pin("a", true, []string{"a", "c"}); err != nil { // b was dealt with
		t.Fatal(err)
	}
	if got := strings.Join(again.Pinned(), " "); got != "c a" {
		t.Errorf("pinned: %q", got)
	}
}
