package mailboxes

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Rombond/MXMail/backend/internal/mxroute"
	"github.com/Rombond/MXMail/backend/internal/store"
)

// Forwards lists the MXRoute forwarders that are not aliases. They live only at MXRoute, so those
// made in its own panel show up too.
func (s *Service) Forwards(ctx context.Context) ([]mxroute.Forwarder, error) {
	aliases, err := s.Store.Aliases(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.MX.Forwarders(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(f mxroute.Forwarder) bool {
		return slices.ContainsFunc(aliases, func(a store.Alias) bool { return a.Address == f.Email })
	}), nil
}

func (s *Service) forward(ctx context.Context, address string) (mxroute.Forwarder, error) {
	list, err := s.Forwards(ctx)
	if err != nil {
		return mxroute.Forwarder{}, err
	}
	i := slices.IndexFunc(list, func(f mxroute.Forwarder) bool { return f.Email == address })
	if i < 0 {
		return mxroute.Forwarder{}, store.ErrNotFound
	}
	return list[i], nil
}

// destinations cleans the list. The special values of MXRoute only make sense alone.
func destinations(address string, list []string) ([]string, error) {
	var out []string
	for _, d := range list {
		d = strings.TrimSpace(d)
		if d == "" || slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, d) }) {
			continue
		}
		special := d == ":blackhole:" || d == ":fail:"
		if !special && !destination.MatchString(d) || strings.EqualFold(d, address) {
			return nil, ErrDestination
		}
		out = append(out, d)
	}
	if len(out) == 0 || len(out) > 1 && slices.ContainsFunc(out, func(d string) bool { return d[0] == ':' }) {
		return nil, ErrDestination
	}
	return out, nil
}

// CreateForward sends the mail of an address elsewhere. The address may also be a mailbox.
func (s *Service) CreateForward(ctx context.Context, address string, to []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	address, err := s.normalize(address)
	if err != nil {
		return err
	}
	if to, err = destinations(address, to); err != nil {
		return err
	}
	all, err := s.MX.Forwarders(ctx) // aliases included
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(f mxroute.Forwarder) bool { return f.Email == address }) {
		return ErrExists
	}
	aliases, err := s.Store.Aliases(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(aliases, func(a store.Alias) bool { return a.Address == address }) {
		return ErrExists
	}
	err = s.MX.CreateForwarder(context.WithoutCancel(ctx), address, to)
	if errors.Is(err, mxroute.ErrConflict) {
		return ErrExists
	}
	return err
}

// UpdateForward deletes and creates again, as MXRoute cannot change a forwarder. If the new one is
// refused, the old one is put back.
func (s *Service) UpdateForward(ctx context.Context, address string, to []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	to, err := destinations(address, to)
	if err != nil {
		return err
	}
	old, err := s.forward(ctx, address)
	if err != nil {
		return err
	}
	if slices.Equal(old.Destinations, to) {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	if err := s.MX.DeleteForwarder(ctx, address); err != nil && !errors.Is(err, mxroute.ErrNotFound) {
		return err
	}
	if err := s.MX.CreateForwarder(ctx, address, to); err != nil {
		if e := s.MX.CreateForwarder(ctx, address, old.Destinations); e != nil {
			return fmt.Errorf("%w (and the old destinations could not be restored, %s: %v)", err, strings.Join(old.Destinations, ", "), e)
		}
		return err
	}
	return nil
}

func (s *Service) DeleteForward(ctx context.Context, address string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.forward(ctx, address); err != nil {
		return err
	}
	err := s.MX.DeleteForwarder(context.WithoutCancel(ctx), address)
	if errors.Is(err, mxroute.ErrNotFound) {
		return nil
	}
	return err
}

// ConvertForward turns a forward into an alias of the mailbox it goes to, which can then send as it.
// MXRoute already forwards the mail, so nothing changes there.
func (s *Service) ConvertForward(ctx context.Context, address string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.forward(ctx, address)
	if err != nil {
		return err
	}
	if len(f.Destinations) != 1 {
		return ErrNotConvertible
	}
	mailbox := strings.ToLower(f.Destinations[0])
	m, err := s.Store.Mailbox(ctx, mailbox)
	if errors.Is(err, store.ErrNotFound) || err == nil && m.Status != store.StatusReady {
		return ErrNotConvertible
	}
	if err != nil {
		return err
	}
	if err := s.free(ctx, address); err != nil {
		return err
	}
	accounts, err := s.MX.Accounts(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(accounts, func(a mxroute.Account) bool { return a.Email == address }) {
		return ErrExists
	}
	return s.Store.InsertAlias(ctx, address, mailbox)
}
