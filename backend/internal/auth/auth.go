// Package auth handles the single admin password and its browser sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/Rombond/MXMail/backend/internal/store"
)

const (
	CookieName  = "mxmail_session"
	Lifetime    = 7 * 24 * time.Hour
	maxFailures = 5
	lockTime    = time.Minute
)

var (
	ErrPassword = errors.New("wrong password")
	ErrLocked   = errors.New("too many attempts, wait a minute")
)

type Service struct {
	Store    *store.Store
	Password string
	// ProxySecret lets a reverse proxy that already signed the admin in vouch for them. Empty = off.
	ProxySecret string

	mu       sync.Mutex
	failures int
	until    time.Time
}

func sum(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// Login returns a new session token. Five wrong passwords in a row lock the login for a minute.
func (s *Service) Login(ctx context.Context, password string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Now().Before(s.until) {
		return "", ErrLocked
	}
	if subtle.ConstantTimeCompare([]byte(sum(password)), []byte(sum(s.Password))) != 1 {
		if s.failures++; s.failures >= maxFailures {
			s.failures, s.until = 0, time.Now().Add(lockTime)
		}
		return "", ErrPassword
	}
	s.failures = 0
	token := rand.Text()
	return token, s.Store.AddSession(ctx, sum(token), time.Now().Add(Lifetime))
}

func (s *Service) Valid(ctx context.Context, token string) bool {
	return token != "" && s.Store.HasSession(ctx, sum(token))
}

// Proxied tells if the request comes from the trusted proxy, with a signed-in user. The proxy sends the
// secret, so reaching this server directly with a forged user header gives nothing.
func (s *Service) Proxied(user, secret string) bool {
	return s.ProxySecret != "" && user != "" && subtle.ConstantTimeCompare([]byte(sum(secret)), []byte(sum(s.ProxySecret))) == 1
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.Store.DeleteSession(ctx, sum(token))
}
