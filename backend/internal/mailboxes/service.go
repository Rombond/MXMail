// Package mailboxes keeps the local mail server and MXRoute in step: every address exists on both sides.
package mailboxes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"

	"github.com/Rombond/MXMail/backend/internal/mxroute"
	"github.com/Rombond/MXMail/backend/internal/store"
)

// Upstream is what the service needs from MXRoute (faked in tests).
type Upstream interface {
	Accounts(ctx context.Context) ([]mxroute.Account, error)
	CreateAccount(ctx context.Context, address, password string, quotaMB int) error
	SetQuota(ctx context.Context, address string, quotaMB int) error
	DeleteAccount(ctx context.Context, address string) error
	Forwarders(ctx context.Context) ([]mxroute.Forwarder, error)
	CreateForwarder(ctx context.Context, address string, destinations []string) error
	DeleteForwarder(ctx context.Context, address string) error
	CheckLogin(ctx context.Context, address, password string) error
}

// Error carries a stable code that the web app translates.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Message }

var (
	ErrInvalidAddress = &Error{"invalid_address", "Invalid address or domain not allowed"}
	ErrWeakPassword   = &Error{"weak_password", "The password must be 10 to 72 bytes long"}
	ErrExists         = &Error{"exists", "This address already exists"}
	ErrExistsUpstream = &Error{"exists_upstream", "This mailbox already exists at MXRoute: import it instead"}
	ErrUpstreamLogin  = &Error{"upstream_login", "MXRoute refused this password"}
	ErrHasAliases     = &Error{"has_aliases", "Delete the aliases of this mailbox first"}
	ErrNotReady       = &Error{"not_ready", "The mailbox must be enabled and ready"}
	ErrPaused         = &Error{"paused", "Turn the MXRoute sync on first, so that no mail is lost"}
	ErrInvalidName    = &Error{"invalid_name", "The name must be 1 to 60 characters long"}
	ErrDestination    = &Error{"invalid_destination", "Enter valid addresses other than the forwarded one, or only :blackhole: or :fail:"}
	ErrNotConvertible = &Error{"not_convertible", "Only a forward to one ready mailbox of this server can become an alias"}
	ErrInvalidEntry   = &Error{"invalid_entry", "Enter an address or a pattern such as *@example.com"}
	ErrFinalSync      = &Error{"final_sync", "The last sync failed, so nothing was deleted at MXRoute"}
)

var errHash = errors.New("unsupported password hash, expected {BLF-CRYPT}")

var bcryptHash = regexp.MustCompile(`^\{BLF-CRYPT\}\$2[aby]\$\d\d\$[./A-Za-z0-9]{53}$`)

var localPart = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

var destination = regexp.MustCompile(`^[^\s@,;:|"<>/\\]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)

type Service struct {
	Store   *store.Store
	MX      Upstream
	Sync    func(ctx context.Context, address string) error // moves what is left before a deletion
	Domains []string

	mu sync.Mutex // changes run one at a time
}

func (s *Service) normalize(address string) (string, error) {
	address = strings.ToLower(strings.TrimSpace(address))
	local, domain, ok := strings.Cut(address, "@")
	if !ok || !localPart.MatchString(local) || !slices.Contains(s.Domains, domain) {
		return "", ErrInvalidAddress
	}
	return address, nil
}

func hash(password string) (string, error) {
	if len(password) < 10 || len(password) > 72 {
		return "", ErrWeakPassword
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), 11)
	return "{BLF-CRYPT}" + string(h), err
}

// free checks that nothing local uses the address yet.
func (s *Service) free(ctx context.Context, address string) error {
	if _, err := s.Store.Mailbox(ctx, address); !errors.Is(err, store.ErrNotFound) {
		if err != nil {
			return err
		}
		return ErrExists
	}
	aliases, err := s.Store.Aliases(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(aliases, func(a store.Alias) bool { return a.Address == address }) {
		return ErrExists
	}
	return nil
}

// Create adds the mailbox here, then at MXRoute with its own random password. If MXRoute fails, the
// mailbox stays in the "error" status and Retry finishes the job.
func (s *Service) Create(ctx context.Context, address, password string, quotaMB int) error {
	h, err := hash(password)
	if err != nil {
		return err
	}
	return s.create(ctx, address, h, quotaMB)
}

// CreateHash is Create with the password hash of another mail server.
func (s *Service) CreateHash(ctx context.Context, address, passwordHash string, quotaMB int) error {
	if !bcryptHash.MatchString(passwordHash) {
		return errHash
	}
	return s.create(ctx, address, passwordHash, quotaMB)
}

func (s *Service) create(ctx context.Context, address, h string, quotaMB int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	address, err := s.normalize(address)
	if err != nil {
		return err
	}
	if err := s.free(ctx, address); err != nil {
		return err
	}
	m := store.Mailbox{Address: address, PasswordHash: h, UpstreamPassword: rand.Text() + "aA1", QuotaMB: quotaMB, Sync: true, Status: store.StatusCreating}
	if err := s.Store.InsertMailbox(ctx, m); err != nil {
		return err
	}
	// From here the work must finish even if the browser goes away.
	ctx = context.WithoutCancel(ctx)
	err = s.provision(ctx, m)
	if errors.Is(err, ErrExistsUpstream) { // someone else's mailbox: leave no trace
		return errors.Join(err, s.Store.DeleteMailbox(ctx, address))
	}
	return err
}

func (s *Service) Retry(ctx context.Context, address string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.Store.Mailbox(ctx, address)
	if err != nil {
		return err
	}
	if m.Status == store.StatusReady {
		return nil
	}
	return s.provision(context.WithoutCancel(ctx), m)
}

func (s *Service) provision(ctx context.Context, m store.Mailbox) error {
	err := s.MX.CreateAccount(ctx, m.Address, m.UpstreamPassword, m.QuotaMB)
	if errors.Is(err, mxroute.ErrConflict) {
		// Ours if an earlier attempt created it: only our random password opens it.
		if err = s.MX.CheckLogin(ctx, m.Address, m.UpstreamPassword); errors.Is(err, mxroute.ErrLogin) {
			err = ErrExistsUpstream
		}
	}
	if err != nil {
		return errors.Join(err, s.Store.SetStatus(ctx, m.Address, store.StatusError, err.Error(), false))
	}
	return s.Store.SetStatus(ctx, m.Address, store.StatusReady, "", true)
}

// Import takes over a mailbox that already exists at MXRoute. From then on the sync empties it there.
func (s *Service) Import(ctx context.Context, address, upstreamPassword, password string) error {
	h, err := hash(password)
	if err != nil {
		return err
	}
	return s.adopt(ctx, address, upstreamPassword, h, true)
}

// ImportHash takes over a mailbox of another mail server with its password hash, so people keep their
// password. The MXRoute sync starts paused: the other server still collects that mail.
func (s *Service) ImportHash(ctx context.Context, address, upstreamPassword, passwordHash string) error {
	if !bcryptHash.MatchString(passwordHash) {
		return errHash
	}
	return s.adopt(ctx, address, upstreamPassword, passwordHash, false)
}

func (s *Service) adopt(ctx context.Context, address, upstreamPassword, h string, collect bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	address, err := s.normalize(address)
	if err != nil {
		return err
	}
	if err := s.free(ctx, address); err != nil {
		return err
	}
	if err := s.MX.CheckLogin(ctx, address, upstreamPassword); err != nil {
		if errors.Is(err, mxroute.ErrLogin) {
			return ErrUpstreamLogin
		}
		return err
	}
	accounts, err := s.MX.Accounts(ctx)
	if err != nil {
		return err
	}
	quota := 0
	for _, a := range accounts {
		if a.Email == address {
			quota = a.QuotaMB
		}
	}
	return s.Store.InsertMailbox(ctx, store.Mailbox{Address: address, PasswordHash: h, UpstreamPassword: upstreamPassword, QuotaMB: quota, Active: true, Sync: collect, Status: store.StatusReady})
}

type Changes struct {
	Password *string
	QuotaMB  *int
	Active   *bool
	Sync     *bool
}

func (s *Service) Update(ctx context.Context, address string, c Changes) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.Store.Mailbox(ctx, address)
	if err != nil {
		return err
	}
	if m.Status != store.StatusReady {
		return ErrNotReady
	}
	var h string
	if c.Password != nil {
		if h, err = hash(*c.Password); err != nil {
			return err
		}
	}
	if c.QuotaMB != nil {
		if err := s.MX.SetQuota(ctx, address, *c.QuotaMB); err != nil {
			return err
		}
		if err := s.Store.SetQuota(ctx, address, *c.QuotaMB); err != nil {
			return err
		}
	}
	if h != "" {
		if err := s.Store.SetPasswordHash(ctx, address, h); err != nil {
			return err
		}
	}
	if c.Sync != nil {
		if err := s.Store.SetSync(ctx, address, *c.Sync); err != nil {
			return err
		}
	}
	if c.Active != nil {
		return s.Store.SetActive(ctx, address, *c.Active)
	}
	return nil
}

// AddAppPassword returns a new password for one app or device. It is shown once: only its hash is kept.
func (s *Service) AddAppPassword(ctx context.Context, address, name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 60 {
		return "", ErrInvalidName
	}
	if _, err := s.Store.Mailbox(ctx, address); err != nil {
		return "", err
	}
	password := strings.ToLower(rand.Text())
	sum := sha256.Sum256([]byte(password))
	return password, s.Store.InsertAppPassword(ctx, address, name, hex.EncodeToString(sum[:]))
}

// Delete removes the mailbox here (its mail files stay on disk). With upstream it is also deleted at
// MXRoute, after a last sync: if that sync fails, nothing is deleted.
func (s *Service) Delete(ctx context.Context, address string, upstream bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.Store.Mailbox(ctx, address)
	if err != nil {
		return err
	}
	aliases, err := s.Store.Aliases(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(aliases, func(a store.Alias) bool { return a.Mailbox == address }) {
		return ErrHasAliases
	}
	ctx = context.WithoutCancel(ctx)
	if upstream {
		if m.Status == store.StatusReady {
			if !m.Active {
				return ErrNotReady
			}
			if !m.Sync {
				return ErrPaused
			}
			if err := s.Sync(ctx, address); err != nil {
				slog.Error("delete: last sync failed", "mailbox", address, "err", err)
				return ErrFinalSync
			}
		} else if err := s.MX.CheckLogin(ctx, address, m.UpstreamPassword); err != nil {
			if !errors.Is(err, mxroute.ErrLogin) {
				return err
			}
			upstream = false // never created, or not ours: nothing to delete there
		}
	}
	if upstream {
		if err := s.MX.DeleteAccount(ctx, address); err != nil && !errors.Is(err, mxroute.ErrNotFound) {
			return err
		}
	}
	return s.Store.DeleteMailbox(ctx, address)
}

// CreateAlias makes MXRoute forward the address to a mailbox, and lets that mailbox send as it.
func (s *Service) CreateAlias(ctx context.Context, address, mailbox string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	address, err := s.normalize(address)
	if err != nil {
		return err
	}
	if err := s.free(ctx, address); err != nil {
		return err
	}
	m, err := s.Store.Mailbox(ctx, mailbox)
	if err != nil {
		return err
	}
	if m.Status != store.StatusReady {
		return ErrNotReady
	}
	accounts, err := s.MX.Accounts(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(accounts, func(a mxroute.Account) bool { return a.Email == address }) {
		return ErrExists
	}
	ctx = context.WithoutCancel(ctx)
	if err := s.MX.CreateForwarder(ctx, address, []string{mailbox}); errors.Is(err, mxroute.ErrConflict) {
		return ErrExists
	} else if err != nil {
		return err
	}
	if err := s.Store.InsertAlias(ctx, address, mailbox); err != nil {
		if e := s.MX.DeleteForwarder(ctx, address); e != nil {
			return fmt.Errorf("%w (and the forwarder is left at MXRoute: %v)", err, e)
		}
		return err
	}
	return nil
}

func (s *Service) DeleteAlias(ctx context.Context, address string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	aliases, err := s.Store.Aliases(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(aliases, func(a store.Alias) bool { return a.Address == address }) {
		return store.ErrNotFound
	}
	ctx = context.WithoutCancel(ctx)
	if err := s.MX.DeleteForwarder(ctx, address); err != nil && !errors.Is(err, mxroute.ErrNotFound) {
		return err
	}
	return s.Store.DeleteAlias(ctx, address)
}
