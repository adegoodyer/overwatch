// Package order keeps how the reader wants the home page's list sorted and which of its lines they put first. Overwatch
// saves both and not the browser, so a phone and a computer show the same.
package order

import (
	"slices"
	"sync"

	"github.com/adegoodyer/overwatch/internal/statefile"
)

// The ways to sort the list.
const (
	Finish  = "finish"  // the earliest unfinished phase of each project first
	Unblock = "unblock" // what holds up the most steps first
	Kind    = "kind"    // the same kind of work together
)

type state struct {
	By     string   `json:"by,omitempty"`     // empty for Finish
	Pinned []string `json:"pinned,omitempty"` // the lines to do first, in the order they were put there
}

// Store is the order. The zero value works and forgets it when Overwatch stops.
type Store struct {
	// Changed, when set, is called after a change
	Changed func()

	mu   sync.Mutex
	path string
	now  state
}

// Remember reads the order saved at path and saves it there from now on.
func (s *Store) Remember(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.path = path
	return statefile.Load(path, &s.now)
}

// By is how the list is sorted.
func (s *Store) By() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now.By == Unblock || s.now.By == Kind {
		return s.now.By
	}
	return Finish
}

// Pinned is the lines to do first, in their order.
func (s *Store) Pinned() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.now.Pinned)
}

// Sort chooses how the list is sorted.
func (s *Store) Sort(by string) error {
	return s.change(func(n *state) { n.By = by })
}

// Pin puts a line after those already first, or takes it back. Of the others only those still listed are kept, so what
// was dealt with doesn't come back first one day.
func (s *Store) Pin(key string, on bool, listed []string) error {
	return s.change(func(n *state) {
		n.Pinned = slices.DeleteFunc(n.Pinned, func(k string) bool { return k == key || !slices.Contains(listed, k) })
		if on {
			n.Pinned = append(n.Pinned, key)
		}
	})
}

// change applies one change to a copy. One that couldn't be saved still holds until Overwatch stops.
func (s *Store) change(do func(*state)) error {
	s.mu.Lock()
	next := state{By: s.now.By, Pinned: slices.Clone(s.now.Pinned)}
	do(&next)
	s.now = next
	var err error
	if s.path != "" {
		err = statefile.Save(s.path, next)
	}
	s.mu.Unlock()
	if s.Changed != nil {
		s.Changed()
	}
	return err
}
