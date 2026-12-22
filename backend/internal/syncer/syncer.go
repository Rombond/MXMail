// Package syncer moves mail from MXRoute to Dovecot with imapsync. A message is deleted at
// MXRoute only once imapsync has stored it (or found it already stored) on our side.
package syncer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Rombond/MXMail/backend/internal/store"
)

const runTimeout = 30 * time.Minute

var ErrDisabled = errors.New("mailbox is disabled, paused or not ready")

// Mover moves everything from one MXRoute mailbox and returns how many messages it moved.
type Mover func(ctx context.Context, address, upstreamPassword string) (int, error)

type Syncer struct {
	Store    *store.Store
	Move     Mover
	Interval time.Duration // 0 = manual only
	Watch    Watcher       // optional: tells when mail arrives, between two intervals

	run     sync.Mutex // one sync at a time
	mu      sync.Mutex
	current string
	ready   map[string]bool // mailboxes with a live watch
}

func syncable(m store.Mailbox) bool {
	return m.Active && m.Sync && m.Status == store.StatusReady
}

// Current is the mailbox being synced, or "".
func (s *Syncer) Current() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

func (s *Syncer) setCurrent(a string) {
	s.mu.Lock()
	s.current = a
	s.mu.Unlock()
}

// Loop syncs every active mailbox at each interval until ctx ends.
func (s *Syncer) Loop(ctx context.Context) {
	if s.Interval <= 0 {
		return
	}
	for {
		s.All(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.Interval):
		}
	}
}

// All syncs every active mailbox, one after the other.
func (s *Syncer) All(ctx context.Context) {
	boxes, err := s.Store.Mailboxes(ctx)
	if err != nil {
		slog.Error("sync: list mailboxes", "err", err)
	}
	for _, m := range boxes {
		if ctx.Err() == nil && syncable(m) {
			_ = s.One(ctx, m.Address, false)
		}
	}
}

// One syncs a mailbox now. Quiet scheduled runs are left out of the history.
func (s *Syncer) One(ctx context.Context, address string, manual bool) error {
	s.run.Lock()
	defer s.run.Unlock()
	m, err := s.Store.Mailbox(ctx, address) // read again: it may have changed while waiting
	if err != nil {
		return err
	}
	if !syncable(m) {
		return ErrDisabled
	}
	s.setCurrent(address)
	defer s.setCurrent("")
	start := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	moved, err := s.Move(runCtx, m.Address, m.UpstreamPassword)
	r := store.SyncRun{Mailbox: address, StartedAt: start.Unix(), Duration: int64(time.Since(start).Seconds()), Moved: moved}
	stopped := err != nil && ctx.Err() != nil // shutdown or pause, not a failure: the next run resumes
	if stopped && moved == 0 {
		return err
	}
	if err != nil && !stopped {
		r.Error = err.Error()
		slog.Error("sync failed", "mailbox", address, "err", err)
	}
	if e := s.Store.RecordSync(context.WithoutCancel(ctx), r, manual || moved > 0 || err != nil); e != nil {
		slog.Error("sync: record", "err", e)
	}
	return err
}

// Account is one side of a transfer.
type Account struct {
	Host, TLSName, User, Password string // TLSName empty = certificate not checked (private network)
}

// Dovecot opens a local mailbox through the master user "sync", without the user's password.
func Dovecot(host, address, master string) Account {
	return Account{Host: host, User: address + "*sync", Password: master}
}

// Imapsync returns a Mover running the imapsync command.
func Imapsync(upstream, dovecot, master string) Mover {
	return func(ctx context.Context, address, password string) (int, error) {
		return transfer(ctx, Account{upstream, upstream, address, password}, Dovecot(dovecot, address, master), "--delete1")
	}
}

// Copy brings a mailbox from another server and leaves the source untouched. It can run again: known
// messages are skipped and flags updated. With mirror, messages missing from the source are deleted here.
func Copy(ctx context.Context, from, to Account, mirror bool) (int, error) {
	if mirror {
		return transfer(ctx, from, to, "--delete2")
	}
	return transfer(ctx, from, to)
}

func transfer(ctx context.Context, from, to Account, extra ...string) (int, error) {
	dir, err := os.MkdirTemp("", "sync-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)
	args := []string{"--automap", "--f1f2", "INBOX.spam=Junk", "--subscribeall", "--noreleasecheck", "--nolog", "--tmpdir", dir, "--nofoldersizes", "--nofoldersizesatend"}
	for i, a := range []Account{from, to} {
		n := strconv.Itoa(i + 1)
		pass := dir + "/pass" + n // never on the command line, where `ps` would show it
		if err := os.WriteFile(pass, []byte(a.Password+"\n"), 0o600); err != nil {
			return 0, err
		}
		args = append(args, "--host"+n, a.Host, "--port"+n, "993", "--ssl"+n, "--user"+n, a.User, "--passfile"+n, pass)
		if a.TLSName != "" {
			for _, o := range []string{"SSL_verify_mode=1", "SSL_verifycn_name=" + a.TLSName, "SSL_verifycn_scheme=imap", "SSL_hostname=" + a.TLSName} {
				args = append(args, "--sslargs"+n, o)
			}
		}
	}
	cmd := exec.CommandContext(ctx, "imapsync", append(args, extra...)...)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 10 * time.Second
	out, err := cmd.CombinedOutput()
	moved, detail := parse(string(out))
	if err != nil {
		if detail == "" {
			detail = err.Error()
		}
		return moved, fmt.Errorf("imapsync: %s", detail)
	}
	return moved, nil
}

var (
	transferred = regexp.MustCompile(`(?m)^Messages transferred\s*:\s*(\d+)`)
	errLine     = regexp.MustCompile(`(?m)^Err \d+/\d+: (.+)$`)
)

func parse(out string) (moved int, detail string) {
	if m := transferred.FindStringSubmatch(out); m != nil {
		moved, _ = strconv.Atoi(m[1])
	}
	if m := errLine.FindStringSubmatch(out); m != nil {
		detail = strings.TrimSpace(m[1])
		if r := []rune(detail); len(r) > 300 {
			detail = string(r[:300]) + "…"
		}
	}
	return moved, detail
}
