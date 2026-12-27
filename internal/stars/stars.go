// Package stars keeps which projects the reader has starred and whether those come first in every list. Overwatch saves
// them and not the browser, so a phone and a computer show the same.
package stars

import (
	"maps"
	"sync"

	"github.com/adegoodyer/overwatch/internal/statefile"
)

type state struct {
	Projects map[string]bool `json:"projects"`        // each as repo/project
	Mixed    bool            `json:"mixed,omitempty"` // starred projects stay in their usual place
}

// Store is the stars. The zero value works and forgets them when Overwatch stops.
type Store struct {
	// Changed, when set, is called after a change
	Changed func()

	mu   sync.Mutex
	path string
	now  state
}

// Remember reads the stars saved at path and saves them there from now on.
func (s *Store) Remember(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.path = path
	return statefile.Load(path, &s.now)
}

// Has says whether a project is starred.
func (s *Store) Has(repo, project string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now.Projects[repo+"/"+project]
}

// First says whether starred projects come first in every list.
func (s *Store) First() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.now.Mixed
}

// Set stars a project or takes its star away.
func (s *Store) Set(repo, project string, on bool) error {
	return s.change(func(n *state) bool {
		key := repo + "/" + project
		if n.Projects[key] == on {
			return false
		}
		if on {
			n.Projects[key] = true
		} else {
			delete(n.Projects, key)
		}
		return true
	})
}

// SetFirst chooses whether starred projects come first.
func (s *Store) SetFirst(first bool) error {
	return s.change(func(n *state) bool {
		was := n.Mixed
		n.Mixed = !first
		return was != n.Mixed
	})
}

// change applies one change to a copy. One that couldn't be saved still holds until Overwatch stops.
func (s *Store) change(do func(*state) bool) error {
	s.mu.Lock()
	next := state{Projects: maps.Clone(s.now.Projects), Mixed: s.now.Mixed}
	if next.Projects == nil {
		next.Projects = map[string]bool{}
	}
	if !do(&next) {
		s.mu.Unlock()
		return nil
	}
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
