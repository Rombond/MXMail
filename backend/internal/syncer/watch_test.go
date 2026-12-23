package syncer

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Rombond/MXMail/backend/internal/imap"
)

// The spam folders are watched too, and a missing one leaves the inbox watch alone.
func TestWatchOneFolders(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	var mu sync.Mutex
	calls := map[string]int{}
	s := &Syncer{Watch: func(ctx context.Context, _, _, folder string, onReady, _ func()) error {
		mu.Lock()
		calls[folder]++
		mu.Unlock()
		if folder == "Junk" {
			return imap.ErrNoFolder
		}
		onReady()
		<-ctx.Done()
		return ctx.Err()
	}}
	var wg sync.WaitGroup
	for _, f := range watched {
		wg.Go(func() { s.watchOne(ctx, "a@example.com", "x", f) })
	}
	time.Sleep(100 * time.Millisecond)
	if !s.Watching("a@example.com") {
		t.Error("the inbox watch should be live")
	}
	wg.Wait()
	for _, f := range []string{"INBOX", "INBOX.spam", "Junk"} {
		if calls[f] != 1 {
			t.Errorf("%s watched %d times", f, calls[f])
		}
	}
}
