package mailboxes

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Rombond/MXMail/backend/internal/mxroute"
	"github.com/Rombond/MXMail/backend/internal/store"
)

type fakeMX struct {
	boxes map[string]string // address -> password
	fwd   map[string][]string
	deny  string // destination refused by CreateForwarder
	fail  error  // returned by CreateAccount
	late  bool   // CreateAccount creates the mailbox, then fails
}

func (f *fakeMX) Accounts(context.Context) (out []mxroute.Account, _ error) {
	for a := range f.boxes {
		out = append(out, mxroute.Account{Email: a, QuotaMB: 50})
	}
	return out, nil
}
func (f *fakeMX) CreateAccount(_ context.Context, a, p string, _ int) error {
	if f.fail != nil && !f.late {
		return f.fail
	}
	if _, ok := f.boxes[a]; ok {
		return mxroute.ErrConflict
	}
	f.boxes[a] = p
	return f.fail
}
func (f *fakeMX) SetQuota(context.Context, string, int) error { return nil }
func (f *fakeMX) DeleteAccount(_ context.Context, a string) error {
	delete(f.boxes, a)
	return nil
}
func (f *fakeMX) Forwarders(context.Context) (out []mxroute.Forwarder, _ error) {
	for a, d := range f.fwd {
		out = append(out, mxroute.Forwarder{Email: a, Destinations: d})
	}
	return out, nil
}
func (f *fakeMX) CreateForwarder(_ context.Context, a string, d []string) error {
	if d[0] == f.deny {
		return errDenied
	}
	f.fwd[a] = d
	return nil
}
func (f *fakeMX) DeleteForwarder(_ context.Context, a string) error { delete(f.fwd, a); return nil }
func (f *fakeMX) CheckLogin(_ context.Context, a, p string) error {
	if got, ok := f.boxes[a]; !ok || got != p {
		return mxroute.ErrLogin
	}
	return nil
}

var errDenied = errors.New("denied")

const addr, pw = "bob@example.com", "correct horse"

func setup(t *testing.T) (*Service, *fakeMX, context.Context) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	mx := &fakeMX{boxes: map[string]string{}, fwd: map[string][]string{}}
	return &Service{Store: st, MX: mx, Domains: []string{"example.com"}, Sync: func(context.Context, string) error { return nil }}, mx, t.Context()
}

func want(t *testing.T, got, target error) {
	t.Helper()
	if !errors.Is(got, target) {
		t.Fatalf("got %v, want %v", got, target)
	}
}

func TestCreate(t *testing.T) {
	s, mx, ctx := setup(t)
	want(t, s.Create(ctx, " Bob@Example.com ", pw, 50), nil)
	m, _ := s.Store.Mailbox(ctx, addr)
	if !m.Active || m.Status != store.StatusReady || mx.boxes[addr] != m.UpstreamPassword || m.UpstreamPassword == pw {
		t.Fatalf("bad mailbox %+v", m)
	}
	want(t, s.Create(ctx, addr, pw, 50), ErrExists)
	want(t, s.Create(ctx, "bob@other.com", pw, 50), ErrInvalidAddress)
	want(t, s.Create(ctx, "../x@example.com", pw, 50), ErrInvalidAddress)
	want(t, s.Create(ctx, "al@example.com", "short", 50), ErrWeakPassword)
}

func TestCreateNeverTakesOverAnExistingMailbox(t *testing.T) {
	s, mx, ctx := setup(t)
	mx.boxes[addr] = "someone else"
	want(t, s.Create(ctx, addr, pw, 50), ErrExistsUpstream)
	_, err := s.Store.Mailbox(ctx, addr)
	want(t, err, store.ErrNotFound)
	want(t, s.Import(ctx, addr, "wrong", pw), ErrUpstreamLogin)
	want(t, s.Import(ctx, addr, "someone else", pw), nil)
}

func TestRetryAfterFailure(t *testing.T) {
	for _, late := range []bool{false, true} { // late: MXRoute created it but the answer was lost
		s, mx, ctx := setup(t)
		mx.fail, mx.late = errors.New("timeout"), late
		want(t, s.Create(ctx, addr, pw, 50), mx.fail)
		if m, _ := s.Store.Mailbox(ctx, addr); m.Active || m.Status != store.StatusError {
			t.Fatalf("late=%v: %+v", late, m)
		}
		mx.fail = nil
		want(t, s.Retry(ctx, addr), nil)
		if m, _ := s.Store.Mailbox(ctx, addr); !m.Active || mx.boxes[addr] != m.UpstreamPassword {
			t.Fatalf("late=%v: %+v", late, m)
		}
	}
}

func TestDelete(t *testing.T) {
	s, mx, ctx := setup(t)
	want(t, s.Create(ctx, addr, pw, 50), nil)
	want(t, s.CreateAlias(ctx, "hi@example.com", addr), nil)
	want(t, s.Delete(ctx, addr, true), ErrHasAliases)
	want(t, s.DeleteAlias(ctx, "hi@example.com"), nil)
	s.Sync = func(context.Context, string) error { return errors.New("down") }
	want(t, s.Delete(ctx, addr, true), ErrFinalSync)
	if _, ok := mx.boxes[addr]; !ok {
		t.Fatal("deleted at MXRoute although the last sync failed")
	}
	want(t, s.Delete(ctx, addr, false), nil)
	if _, ok := mx.boxes[addr]; !ok {
		t.Fatal("local deletion also deleted at MXRoute")
	}
}

func TestDeleteFailedMailboxKeepsForeignOne(t *testing.T) {
	s, mx, ctx := setup(t)
	mx.fail = errors.New("timeout")
	_ = s.Create(ctx, addr, pw, 50)
	mx.boxes[addr] = "someone else"
	want(t, s.Delete(ctx, addr, true), nil)
	if _, ok := mx.boxes[addr]; !ok {
		t.Fatal("deleted a mailbox that is not ours")
	}
}

func TestImportHashStartsPaused(t *testing.T) {
	s, mx, ctx := setup(t)
	mx.boxes[addr] = "up"
	h, _ := hash(pw)
	if s.ImportHash(ctx, addr, "up", "{SSHA}x") == nil {
		t.Fatal("bad hash accepted")
	}
	want(t, s.ImportHash(ctx, addr, "up", h), nil)
	m, _ := s.Store.Mailbox(ctx, addr)
	if m.Sync || !m.Active || m.PasswordHash != h {
		t.Fatalf("%+v", m)
	}
	want(t, s.Delete(ctx, addr, true), ErrPaused)
	if _, ok := mx.boxes[addr]; !ok {
		t.Fatal("deleted at MXRoute while paused")
	}
}

func TestAppPasswordsGoWithTheMailbox(t *testing.T) {
	s, _, ctx := setup(t)
	want(t, s.Create(ctx, addr, pw, 50), nil)
	_, err := s.AddAppPassword(ctx, addr, " ")
	want(t, err, ErrInvalidName)
	p, err := s.AddAppPassword(ctx, addr, "phone")
	want(t, err, nil)
	if list, _ := s.Store.AppPasswords(ctx, addr); len(p) < 20 || len(list) != 1 || list[0].Name != "phone" {
		t.Fatal(p, list)
	}
	want(t, s.Delete(ctx, addr, false), nil)
	if list, _ := s.Store.AppPasswords(ctx, addr); len(list) != 0 {
		t.Fatal("app password survived its mailbox")
	}
}
