package syncer

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Rombond/MXMail/backend/internal/imap"
)

const (
	reconcileEvery = 10 * time.Second
	minRetry       = 10 * time.Second
	maxRetry       = 5 * time.Minute
)

// Watcher keeps a connection to the MXRoute mailbox and calls onMail when mail is there. onReady
// means the watch is live. It returns when the connection ends.
type Watcher func(ctx context.Context, address, password string, onReady, onMail func()) error

// Watching tells if new mail of this mailbox is announced right away.
func (s *Syncer) Watching(address string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ready[address]
}

func (s *Syncer) setReady(address string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready == nil {
		s.ready = map[string]bool{}
	}
	if on {
		s.ready[address] = true
	} else {
		delete(s.ready, address)
	}
}

// WatchAll keeps one watch per synced mailbox, following creations, pauses and deletions. The interval
// sync still runs: it covers the spam folder and broken connections.
func (s *Syncer) WatchAll(ctx context.Context) {
	if s.Interval <= 0 || s.Watch == nil {
		return
	}
	type key struct{ address, password string }
	running := map[key]context.CancelFunc{}
	for {
		boxes, err := s.Store.Mailboxes(ctx)
		if err == nil {
			wanted := map[key]bool{}
			for _, m := range boxes {
				if syncable(m) {
					wanted[key{m.Address, m.UpstreamPassword}] = true
				}
			}
			for k, stop := range running {
				if !wanted[k] {
					stop()
					delete(running, k)
				}
			}
			for k := range wanted {
				if running[k] == nil {
					c, stop := context.WithCancel(ctx)
					running[k] = stop
					go s.watchOne(c, k.address, k.password)
				}
			}
		} else if ctx.Err() == nil {
			slog.Error("watch: list mailboxes", "err", err)
		}
		select {
		case <-ctx.Done():
			for _, stop := range running {
				stop()
			}
			return
		case <-time.After(reconcileEvery):
		}
	}
}

func (s *Syncer) watchOne(ctx context.Context, address, password string) {
	wait := minRetry
	for ctx.Err() == nil {
		start := time.Now()
		err := s.Watch(ctx, address, password, func() { s.setReady(address, true) }, func() { _ = s.One(ctx, address, false) })
		s.setReady(address, false)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > maxRetry {
			wait = minRetry
		}
		if errors.Is(err, imap.ErrLogin) {
			wait = maxRetry // do not hammer MXRoute with a wrong password
		}
		slog.Warn("watch stopped, retrying", "mailbox", address, "err", err, "in", wait.String())
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(wait*2, maxRetry)
	}
}
