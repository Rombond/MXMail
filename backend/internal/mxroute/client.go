// Package mxroute is the only code that talks to MXRoute (API and IMAP login check).
// Spec: https://api.mxroute.com/openapi.yaml
package mxroute

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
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

func (c *Client) CreateForwarder(ctx context.Context, address, destination string) error {
	base, local, err := c.path(address, "forwarders")
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, base, map[string]any{"alias": local, "destinations": []string{destination}}, nil)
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
	if strings.ContainsAny(address+password, "\r\n\x00") {
		return ErrLogin
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	d := tls.Dialer{Config: &tls.Config{ServerName: c.Server, MinVersion: tls.VersionTLS12}}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(c.Server, "993"))
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	r := bufio.NewReader(conn)
	if _, err := r.ReadString('\n'); err != nil {
		return err
	}
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	if _, err := fmt.Fprintf(conn, "a LOGIN \"%s\" \"%s\"\r\n", quote.Replace(address), quote.Replace(password)); err != nil {
		return err
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		if rest, ok := strings.CutPrefix(line, "a "); ok {
			if !strings.HasPrefix(rest, "OK") {
				return ErrLogin
			}
			_, _ = fmt.Fprint(conn, "b LOGOUT\r\n")
			return nil
		}
	}
}
