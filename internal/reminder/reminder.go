// Package reminder decides which PRs need a notification and persists when
// each PR was last notified.
package reminder

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/opsidao/review_requested_reminder/internal/config"
	"github.com/opsidao/review_requested_reminder/internal/ghprs"
)

// MaxIndividual is how many per-PR notifications are sent in one check before
// the rest are folded into a single summary notification.
const MaxIndividual = 5

// slack absorbs timer jitter so a remind interval that is a multiple of the
// check interval fires on the expected tick rather than one tick later.
const slack = 30 * time.Second

type State struct {
	// PR URL -> last time a notification was sent for it.
	Notified map[string]time.Time `json:"notified"`
}

func StatePath(dir string) string { return filepath.Join(dir, "state.json") }

func LoadState(path string) (*State, error) {
	st := &State{Notified: map[string]time.Time{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, st); err != nil {
		return &State{Notified: map[string]time.Time{}}, fmt.Errorf("parsing %s: %w", path, err)
	}
	if st.Notified == nil {
		st.Notified = map[string]time.Time{}
	}
	return st, nil
}

func (s *State) Save(path string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(path, data)
}

// Plan is the outcome of a check: PRs to notify individually and how many
// further due PRs to summarise in one notification.
type Plan struct {
	Individual []ghprs.PR
	Summarized int
}

// Update forgets PRs no longer pending (so a re-request notifies immediately),
// selects the PRs due for a notification and marks them as notified at now.
// remind == 0 means never re-notify.
func (s *State) Update(pending []ghprs.PR, now time.Time, remind time.Duration) Plan {
	current := make(map[string]bool, len(pending))
	for _, pr := range pending {
		current[pr.URL] = true
	}
	for url := range s.Notified {
		if !current[url] {
			delete(s.Notified, url)
		}
	}

	var due []ghprs.PR
	for _, pr := range pending {
		last, seen := s.Notified[pr.URL]
		if !seen || (remind > 0 && now.Sub(last)+slack >= remind) {
			due = append(due, pr)
			s.Notified[pr.URL] = now
		}
	}

	if len(due) <= MaxIndividual {
		return Plan{Individual: due}
	}
	return Plan{Individual: due[:MaxIndividual], Summarized: len(due) - MaxIndividual}
}
