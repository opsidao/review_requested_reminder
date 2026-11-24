package reminder

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/opsidao/review_requested_reminder/internal/ghprs"
)

func prs(ids ...int) []ghprs.PR {
	out := make([]ghprs.PR, 0, len(ids))
	for _, id := range ids {
		out = append(out, ghprs.PR{URL: fmt.Sprintf("https://github.com/o/r/pull/%d", id), Number: id})
	}
	return out
}

func numbers(p []ghprs.PR) []int {
	out := []int{}
	for _, pr := range p {
		out = append(out, pr.Number)
	}
	return out
}

func TestUpdateRemindsAfterInterval(t *testing.T) {
	st := &State{Notified: map[string]time.Time{}}
	t0 := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	tick := 15 * time.Minute

	if got := st.Update(prs(1), t0, time.Hour); len(got.Individual) != 1 {
		t.Fatalf("first sighting should notify: %+v", got)
	}
	for i := 1; i < 4; i++ {
		if got := st.Update(prs(1), t0.Add(time.Duration(i)*tick), time.Hour); len(got.Individual) != 0 {
			t.Fatalf("tick %d should be quiet: %+v", i, got)
		}
	}
	// Slightly early tick (timer jitter) still counts as due.
	if got := st.Update(prs(1), t0.Add(4*tick-time.Second), time.Hour); len(got.Individual) != 1 {
		t.Fatalf("should remind after an hour: %+v", got)
	}
}

func TestUpdateNeverRemind(t *testing.T) {
	st := &State{Notified: map[string]time.Time{}}
	t0 := time.Now()
	st.Update(prs(1), t0, 0)
	if got := st.Update(prs(1), t0.Add(48*time.Hour), 0); len(got.Individual) != 0 {
		t.Fatalf("never-remind should not re-notify: %+v", got)
	}
}

func TestUpdateReappearingPRIsNew(t *testing.T) {
	st := &State{Notified: map[string]time.Time{}}
	t0 := time.Now()
	st.Update(prs(1, 2), t0, time.Hour)
	st.Update(prs(2), t0.Add(time.Minute), time.Hour)
	got := st.Update(prs(1, 2), t0.Add(2*time.Minute), time.Hour)
	if n := numbers(got.Individual); len(n) != 1 || n[0] != 1 {
		t.Fatalf("reappearing PR should notify immediately, got %v", n)
	}
}

func TestUpdateCapsBurst(t *testing.T) {
	st := &State{Notified: map[string]time.Time{}}
	got := st.Update(prs(1, 2, 3, 4, 5, 6, 7), time.Now(), time.Hour)
	if len(got.Individual) != MaxIndividual || got.Summarized != 2 {
		t.Fatalf("unexpected plan %+v", got)
	}
	if len(st.Notified) != 7 {
		t.Fatalf("all due PRs must be marked, got %d", len(st.Notified))
	}
}

func TestStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	st.Update(prs(9), now, time.Hour)
	if err := st.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Notified[prs(9)[0].URL].Equal(now) {
		t.Fatalf("round trip lost data: %+v", loaded)
	}
}
