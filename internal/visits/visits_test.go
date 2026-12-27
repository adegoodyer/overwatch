package visits

import (
	"path/filepath"
	"testing"
	"time"
)

func TestTheNewsStartsWhereTheLastVisitEnded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "visits.json")
	at := func(h, m int) time.Time { return time.Date(2027, 1, 20, h, m, 0, 0, time.UTC) }
	s := &Store{}
	if err := s.Remember(path); err != nil {
		t.Fatal(err)
	}
	open := func(when, want time.Time) {
		t.Helper()
		if err := s.Open(when); err != nil {
			t.Fatal(err)
		}
		if got := s.From(when); !got.Equal(want) {
			t.Errorf("opened at %s: the news starts at %s, want %s", when, got, want)
		}
	}
	open(at(9, 0), at(9, 0).Add(-24*time.Hour))   // the first visit
	open(at(9, 40), at(9, 0).Add(-24*time.Hour))  // the same one
	open(at(10, 30), at(9, 0).Add(-24*time.Hour)) // and still
	open(at(14, 0), at(10, 30))                   // back after an hour away
	s = &Store{}                                  // a restart
	if err := s.Remember(path); err != nil {
		t.Fatal(err)
	}
	open(at(14, 20), at(10, 30))
	if err := s.Read(at(14, 25)); err != nil {
		t.Fatal(err)
	}
	open(at(14, 30), at(14, 25))
}
