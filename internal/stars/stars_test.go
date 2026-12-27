package stars

import (
	"path/filepath"
	"testing"
)

func TestStarsOutliveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stars.json")
	changed := 0
	s := &Store{Changed: func() { changed++ }}
	if err := s.Remember(path); err != nil {
		t.Fatal(err)
	}
	if !s.First() {
		t.Error("starred projects don't come first to begin with")
	}
	for _, c := range []struct {
		project string
		on      bool
	}{{"ledger", true}, {"ledger", true}, {"certs", true}, {"certs", false}, {"wallboard", false}} {
		if err := s.Set("example", c.project, c.on); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetFirst(false); err != nil {
		t.Fatal(err)
	}
	if changed != 4 {
		t.Errorf("told of %d changes, want 4", changed)
	}
	again := &Store{}
	if err := again.Remember(path); err != nil {
		t.Fatal(err)
	}
	if !again.Has("example", "ledger") || again.Has("example", "certs") || again.Has("other", "ledger") || again.First() {
		t.Error("the stars changed over a restart")
	}
}
