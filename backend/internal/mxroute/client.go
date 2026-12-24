// Package mxroute is the only code that talks to MXRoute (API and IMAP login check).
// Spec: https://api.mxroute.com/openapi.yaml
package mxroute

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Rombond/MXMail/backend/internal/imap"
)

var (
	ErrConflict  = errors.New("already exists at MXRoute")
	ErrNotFound  = errors.New("not found at MXRoute")
	ErrForbidden = errors.New("domain not allowed by MX_DOMAINS")
	ErrLogin     = errors.New("MXRoute refused this mailbox password")
)

// Client reaches a whole MXRoute account, so every domain call is checked against Domains.
type Client struct {
	BaseURL, Server, Username, Key string
	Domains                        []string
	HTTP                           *http.Client
}

type Account struct {
	Username string  `json:"username"`
	Email    string  `json:"email"`
	QuotaMB  int     `json:"quota"`
	UsageMB  float64 `json:"usage"`
}

type Forwarder struct {
	Alias        string   `json:"alias"`
	Email        string   `json:"email"`
	Destinations []string `json:"destinations"`
}

type Quota struct {
	Used  int64 `json:"total_used"`
	Limit int64 `json:"total_limit"`
}

type MXHost struct {
	Hostname string `json:"hostname"`
}

// DNS is what MXRoute expects a domain to publish.
type DNS struct {
	MX  []MXHost `json:"mx_records"`
	SPF struct {
		Value string `json:"value"`
	} `json:"spf"`
	DKIM struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"dkim"`
}

func (c *Client) DNS(ctx context.Context, domain string) (d DNS, err error) {
	if !slices.Contains(c.Domains, domain) {
		return d, ErrForbidden
	}
	err = c.do(ctx, http.MethodGet, "/domains/"+url.PathEscape(domain)+"/dns", nil, &d)
	return d, err
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("X-Server", c.Server)
	req.Header.Set("X-Username", c.Username)
	req.Header.Set("X-API-Key", c.Key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "MXMail")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		switch resp.StatusCode {
		case http.StatusConflict:
			return ErrConflict
		case http.StatusNotFound:
			return ErrNotFound
		}
		var e struct {
			Error struct{ Code, Message string }
		}
		_ = json.Unmarshal(raw, &e)
		return fmt.Errorf("MXRoute API %d: %s", resp.StatusCode, strings.TrimSpace(e.Error.Code+" "+e.Error.Message))
	}
	if out == nil {
		return nil
	}
	env := struct{ Data any }{out}
	return json.Unmarshal(raw, &env)
}

func (c *Client) path(address, kind string) (base, local string, err error) {
	local, domain, _ := strings.Cut(address, "@")
	if local == "" || !slices.Contains(c.Domains, domain) {
		return "", "", ErrForbidden
	}
	return "/domains/" + url.PathEscape(domain) + "/" + kind, local, nil
}

func (c *Client) Accounts(ctx context.Context) ([]Account, error) {
	var all []Account
	for _, d := range c.Domains {
		var out []Account
		if err := c.do(ctx, http.MethodGet, "/domains/"+url.PathEscape(d)+"/email-accounts", nil, &out); err != nil {
			return nil, fmt.Errorf("%s: %w", d, err)
		}
		all = append(all, out...)
	}
	return all, nil
}

func (c *Client) CreateAccount(ctx context.Context, address, password string, quotaMB int) error {
	base, local, err := c.path(address, "email-accounts")
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, base, map[string]any{"username": local, "password": password, "quota": quotaMB}, nil)
}

func (c *Client) SetQuota(ctx context.Context, address string, quotaMB int) error {
	base, local, err := c.path(address, "email-accounts")
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPatch, base+"/"+url.PathEscape(local), map[string]any{"quota": quotaMB}, nil)
}

func (c *Client) DeleteAccount(ctx context.Context, address string) error {
	base, local, err := c.path(address, "email-accounts")
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodDelete, base+"/"+url.PathEscape(local), nil, nil)
}

func (c *Client) Forwarders(ctx context.Context) ([]Forwarder, error) {
	var all []Forwarder
	for _, d := range c.Domains {
		var out []Forwarder
		if err := c.do(ctx, http.MethodGet, "/domains/"+url.PathEscape(d)+"/forwarders", nil, &out); err != nil {
			return nil, fmt.Errorf("%s: %w", d, err)
		}
		all = append(all, out...)
	}
	return all, nil
}

func (c *Client) CreateForwarder(ctx context.Context, address string, destinations []string) error {
	base, local, err := c.path(address, "forwarders")
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, base, map[string]any{"alias": local, "destinations": destinations}, nil)
}

func (c *Client) DeleteForwarder(ctx context.Context, address string) error {
	base, local, err := c.path(address, "forwarders")
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodDelete, base+"/"+url.PathEscape(local), nil, nil)
}

func (c *Client) Quota(ctx context.Context) (q Quota, err error) {
	err = c.do(ctx, http.MethodGet, "/quota", nil, &q)
	return q, err
}

// CheckLogin opens an IMAP session with the mailbox password, then closes it.
func (c *Client) CheckLogin(ctx context.Context, address, password string) error {
	s, err := imap.Login(ctx, c.Server, &tls.Config{MinVersion: tls.VersionTLS12}, address, password)
	if errors.Is(err, imap.ErrLogin) {
		return ErrLogin
	}
	if err != nil {
		return err
	}
	s.Close()
	return nil
}

// CatchAll says what happens to mail for an address that does not exist.
type CatchAll struct {
	Type    string `json:"type" enum:"fail,blackhole,address"`
	Address string `json:"address,omitempty" doc:"Only with the type address"`
}

// The two spam lists of a domain, as MXRoute names them.
const (
	Whitelist = "whitelist"
	Blacklist = "blacklist"
)

func (c *Client) domain(ctx context.Context, method, domain, path string, body, out any) error {
	if !slices.Contains(c.Domains, domain) {
		return ErrForbidden
	}
	return c.do(ctx, method, "/domains/"+url.PathEscape(domain)+path, body, out)
}

func (c *Client) CatchAll(ctx context.Context, domain string) (out CatchAll, err error) {
	err = c.domain(ctx, http.MethodGet, domain, "/catch-all", nil, &out)
	return out, err
}

func (c *Client) SetCatchAll(ctx context.Context, domain string, v CatchAll) error {
	return c.domain(ctx, http.MethodPatch, domain, "/catch-all", v, nil)
}

type spamSettings struct {
	HighScore int `json:"high_score"`
}

// SpamScore is the score from which MXRoute deletes a message.
func (c *Client) SpamScore(ctx context.Context, domain string) (int, error) {
	var out spamSettings
	err := c.domain(ctx, http.MethodGet, domain, "/spam/settings", nil, &out)
	return out.HighScore, err
}

func (c *Client) SetSpamScore(ctx context.Context, domain string, score int) error {
	return c.domain(ctx, http.MethodPatch, domain, "/spam/settings", spamSettings{score}, nil)
}

func (c *Client) SpamList(ctx context.Context, domain, list string) (out []string, err error) {
	err = c.domain(ctx, http.MethodGet, domain, "/spam/"+list, nil, &out)
	return out, err
}

func (c *Client) AddSpamEntry(ctx context.Context, domain, list, entry string) error {
	return c.domain(ctx, http.MethodPost, domain, "/spam/"+list, map[string]string{"entry": entry}, nil)
}

func (c *Client) DeleteSpamEntry(ctx context.Context, domain, list, entry string) error {
	return c.domain(ctx, http.MethodDelete, domain, "/spam/"+list+"/"+url.PathEscape(entry), nil, nil)
}
