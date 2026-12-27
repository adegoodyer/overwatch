// Package visits keeps when the reader last looked at the home page, which is where its news starts. Overwatch saves it
// and not the browser, so news read on a computer isn't news again on a phone.
package visits

import (
	"sync"
	"time"

	"github.com/adegoodyer/overwatch/internal/statefile"
)

// away is how long without opening the page ends a visit.
const away = time.Hour

// first is how far back the news goes before there has been a visit.
const first = 24 * time.Hour

type state struct {
	From time.Time `json:"from"` // the news starts here: the end of the visit before this one, or when it was marked as read
	Last time.Time `json:"last"` // when the page was last opened
}

// Store is the visits. The zero value works and forgets them when Overwatch stops.
type Store struct {
	mu   sync.Mutex
	path string
	now  state
}

// Remember reads the visits saved at path and saves them there from now on.
func (s *Store) Remember(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.path = path
	return statefile.Load(path, &s.now)
}

// Open notes that the page was opened. After an hour away that is a new visit, and the news starts where the last ended.
func (s *Store) Open(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := state{From: s.now.From, Last: now}
	switch {
	case s.now.Last.IsZero():
		next.From = now.Add(-first)
	case now.Sub(s.now.Last) > away:
		next.From = s.now.Last
	}
	return s.set(next)
}

// Read marks the news as read.
func (s *Store) Read(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.set(state{From: now, Last: now})
}

// From is where the news starts.
func (s *Store) From(now time.Time) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now.From.IsZero() {
		return now.Add(-first)
	}
	return s.now.From
}

// set holds the new state even when it couldn't be saved; the caller has the lock.
func (s *Store) set(next state) error {
	s.now = next
	if s.path == "" {
		return nil
	}
	return statefile.Save(s.path, next)
}
