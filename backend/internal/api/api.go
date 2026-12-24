// Package api holds the HTTP handlers. They stay thin: the logic lives in the service packages.
package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"
	_ "time/tzdata" // the image may have no time zones

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/Rombond/MXMail/backend/internal/auth"
	"github.com/Rombond/MXMail/backend/internal/dnscheck"
	"github.com/Rombond/MXMail/backend/internal/imap"
	"github.com/Rombond/MXMail/backend/internal/mailboxes"
	"github.com/Rombond/MXMail/backend/internal/mxroute"
	"github.com/Rombond/MXMail/backend/internal/postfix"
	"github.com/Rombond/MXMail/backend/internal/store"
	"github.com/Rombond/MXMail/backend/internal/syncer"
)

type Deps struct {
	Store   *store.Store
	Auth    *auth.Service
	Boxes   *mailboxes.Service
	Syncer  *syncer.Syncer
	MX      *mxroute.Client
	Domains []string
	// Usage reads what a local mailbox holds.
	Client ClientSettings
	DNS    dnscheck.Resolver
	Queue  func(ctx context.Context) ([]postfix.Message, error)
	Usage  func(ctx context.Context, address string) (imap.Usage, error)
}

type Mailbox struct {
	Address       string   `json:"address"`
	Active        bool     `json:"active"`
	Status        string   `json:"status" enum:"creating,ready,error"`
	Sync          bool     `json:"sync" doc:"Mail is collected from MXRoute"`
	Watching      bool     `json:"watching" doc:"New mail is collected right away"`
	Error         string   `json:"error"`
	QuotaMB       int      `json:"quotaMb" doc:"Quota at MXRoute, 0 = unlimited"`
	UsageMB       *float64 `json:"usageMb,omitempty" doc:"Used at MXRoute; missing when MXRoute did not answer"`
	Messages      *int64   `json:"messages,omitempty" doc:"Stored here; missing when disabled or unreadable"`
	Bytes         *int64   `json:"bytes,omitempty"`
	CreatedAt     int64    `json:"createdAt"`
	LastSyncAt    int64    `json:"lastSyncAt"`
	LastSyncError string   `json:"lastSyncError"`
}

type MailboxList struct {
	Mailboxes     []Mailbox `json:"mailboxes"`
	Unmanaged     []string  `json:"unmanaged" doc:"Mailboxes that exist only at MXRoute"`
	UpstreamError string    `json:"upstreamError"`
	Syncing       string    `json:"syncing" doc:"Mailbox being synced, or empty"`
}

type Alias struct {
	Address string `json:"address"`
	Mailbox string `json:"mailbox"`
}

type Forward struct {
	Address      string   `json:"address"`
	Destinations []string `json:"destinations"`
}

type AliasList struct {
	Aliases       []Alias   `json:"aliases"`
	Forwards      []Forward `json:"forwards" doc:"Forwarders at MXRoute that are not aliases"`
	UpstreamError string    `json:"upstreamError"`
}

// ClientSettings is what a mail app needs to connect.
type ClientSettings struct {
	Host     string `json:"host"`
	IMAPPort int    `json:"imapPort" doc:"SSL/TLS"`
	SMTPPort int    `json:"smtpPort" doc:"STARTTLS"`
}

type DomainDNS struct {
	Domain  string            `json:"domain"`
	Records []dnscheck.Record `json:"records"`
	Error   string            `json:"error" doc:"Set when MXRoute did not say what it expects"`
}

type Overview struct {
	Client       ClientSettings `json:"client"`
	Domains      []string       `json:"domains"`
	SyncInterval int            `json:"syncInterval" doc:"Seconds, 0 = manual only"`
	QuotaUsed    int64          `json:"quotaUsed" doc:"Bytes used by the whole MXRoute account"`
	QuotaLimit   int64          `json:"quotaLimit"`
}

type Day struct {
	Date  string `json:"date" format:"date"`
	Moved int64  `json:"moved"`
}

type body[T any] struct{ Body T }
type AddressPath struct {
	Address string `path:"address" maxLength:"320"`
}

// days shown by the dashboard chart.
const days = 30

func init() { huma.DefaultArrayNullable = false }

// fail turns a service error into an HTTP error with a code the web app can translate.
func fail(err error) error {
	coded := func(status int, code, msg string) error {
		return huma.NewError(status, msg, &huma.ErrorDetail{Location: "code", Value: code})
	}
	var e *mailboxes.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &e):
		if e == mailboxes.ErrInvalidAddress || e == mailboxes.ErrInvalidName || e == mailboxes.ErrDestination || e == mailboxes.ErrInvalidEntry || e == mailboxes.ErrWeakPassword {
			return coded(http.StatusUnprocessableEntity, e.Code, e.Message)
		}
		return coded(http.StatusConflict, e.Code, e.Message)
	case errors.Is(err, store.ErrNotFound):
		return coded(http.StatusNotFound, "not_found", "Not found")
	case errors.Is(err, auth.ErrPassword):
		return coded(http.StatusUnauthorized, "wrong_password", "Wrong password")
	case errors.Is(err, auth.ErrLocked):
		return coded(http.StatusTooManyRequests, "locked", "Too many attempts, wait a minute")
	}
	slog.Error("request failed", "err", err)
	return coded(http.StatusBadGateway, "upstream", err.Error())
}

func Register(r chi.Router, d Deps) huma.API {
	cfg := huma.DefaultConfig("MXMail", "0.1.0")
	cfg.Servers = []*huma.Server{{URL: "/api/v1"}}
	cfg.CreateHooks = nil
	cfg.DocsPath = ""
	var api huma.API
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(requireSession(d))
		api = humachi.New(r, cfg)
		registerSession(api, d)
		registerMailboxes(api, d)
		registerAppPasswords(api, d)
		registerAliases(api, d)
		registerForwards(api, d)
		registerFilters(api, d)
		registerQueue(api, d)
		registerSync(api, d)
	})
	return api
}

// requireSession guards everything except the session endpoint itself.
func requireSession(d Deps) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v1/session" && !d.Auth.Proxied(r.Header.Get("Remote-User"), r.Header.Get("X-SSO-Secret")) {
				c, err := r.Cookie(auth.CookieName)
				if err != nil || !d.Auth.Valid(r.Context(), c.Value) {
					w.Header().Set("Content-Type", "application/problem+json")
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = w.Write([]byte(`{"status":401,"title":"Unauthorized"}`))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

type SessionCookie struct {
	Session string `cookie:"mxmail_session"`
}
type setCookie struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

func cookie(value string, age int, https bool) http.Cookie {
	return http.Cookie{Name: auth.CookieName, Value: value, Path: "/", MaxAge: age, HttpOnly: true, Secure: https, SameSite: http.SameSiteStrictMode}
}

func registerSession(api huma.API, d Deps) {
	type session struct {
		Authenticated bool `json:"authenticated"`
		SSO           bool `json:"sso" doc:"Signed in by the reverse proxy"`
	}
	huma.Get(api, "/session", func(ctx context.Context, in *struct {
		SessionCookie
		User   string `header:"Remote-User" hidden:"true"`
		Secret string `header:"X-SSO-Secret" hidden:"true"`
	}) (*body[session], error) {
		sso := d.Auth.Proxied(in.User, in.Secret)
		return &body[session]{session{sso || d.Auth.Valid(ctx, in.Session), sso}}, nil
	})
	huma.Post(api, "/session", func(ctx context.Context, in *struct {
		Proto string `header:"X-Forwarded-Proto"`
		Body  struct {
			Password string `json:"password" maxLength:"200"`
		}
	}) (*setCookie, error) {
		token, err := d.Auth.Login(ctx, in.Body.Password)
		if err != nil {
			return nil, fail(err)
		}
		return &setCookie{cookie(token, int(auth.Lifetime.Seconds()), in.Proto == "https")}, nil
	})
	huma.Delete(api, "/session", func(ctx context.Context, in *SessionCookie) (*setCookie, error) {
		if err := d.Auth.Logout(ctx, in.Session); err != nil {
			return nil, fail(err)
		}
		return &setCookie{cookie("", -1, false)}, nil
	})
}

func registerMailboxes(api huma.API, d Deps) {
	huma.Get(api, "/mailboxes", func(ctx context.Context, _ *struct{}) (*body[MailboxList], error) {
		local, err := d.Store.Mailboxes(ctx)
		if err != nil {
			return nil, fail(err)
		}
		out := MailboxList{Mailboxes: []Mailbox{}, Unmanaged: []string{}, Syncing: d.Syncer.Current()}
		// The local list stays usable when MXRoute is down.
		accounts, err := d.MX.Accounts(ctx)
		if err != nil {
			out.UpstreamError = err.Error()
		}
		usage := map[string]mxroute.Account{}
		for _, a := range accounts {
			usage[a.Email] = a
		}
		stored := storedHere(ctx, d, local)
		for i, m := range local {
			b := Mailbox{Address: m.Address, Active: m.Active, Sync: m.Sync, Watching: m.Active && m.Sync && d.Syncer.Watching(m.Address), Status: m.Status, Error: m.Error, QuotaMB: m.QuotaMB, CreatedAt: m.CreatedAt, LastSyncAt: m.LastSyncAt, LastSyncError: m.LastSyncError}
			if a, ok := usage[m.Address]; ok {
				b.UsageMB, b.QuotaMB = &a.UsageMB, a.QuotaMB
				delete(usage, m.Address)
			}
			if u := stored[i]; u != nil {
				b.Messages, b.Bytes = &u.Messages, &u.Bytes
			}
			out.Mailboxes = append(out.Mailboxes, b)
		}
		for _, a := range accounts {
			if _, ok := usage[a.Email]; ok {
				out.Unmanaged = append(out.Unmanaged, a.Email)
			}
		}
		return &body[MailboxList]{out}, nil
	})
	huma.Post(api, "/mailboxes", func(ctx context.Context, in *body[struct {
		Address  string `json:"address" maxLength:"320"`
		Password string `json:"password"`
		QuotaMB  int    `json:"quotaMb" minimum:"0" maximum:"999999"`
	}]) (*struct{}, error) {
		return nil, fail(d.Boxes.Create(ctx, in.Body.Address, in.Body.Password, in.Body.QuotaMB))
	})
	huma.Post(api, "/mailbox-imports", func(ctx context.Context, in *body[struct {
		Address          string `json:"address" maxLength:"320"`
		UpstreamPassword string `json:"upstreamPassword" minLength:"1" doc:"Current password at MXRoute"`
		Password         string `json:"password" doc:"Password for the local mailbox"`
	}]) (*struct{}, error) {
		return nil, fail(d.Boxes.Import(ctx, in.Body.Address, in.Body.UpstreamPassword, in.Body.Password))
	})
	huma.Patch(api, "/mailboxes/{address}", func(ctx context.Context, in *struct {
		AddressPath
		Body struct {
			Password *string `json:"password,omitempty"`
			QuotaMB  *int    `json:"quotaMb,omitempty" minimum:"0" maximum:"999999"`
			Active   *bool   `json:"active,omitempty"`
			Sync     *bool   `json:"sync,omitempty"`
		}
	}) (*struct{}, error) {
		return nil, fail(d.Boxes.Update(ctx, in.Address, mailboxes.Changes{Password: in.Body.Password, QuotaMB: in.Body.QuotaMB, Active: in.Body.Active, Sync: in.Body.Sync}))
	})
	huma.Delete(api, "/mailboxes/{address}", func(ctx context.Context, in *struct {
		AddressPath
		Upstream bool `query:"upstream" doc:"Also delete the mailbox at MXRoute"`
	}) (*struct{}, error) {
		return nil, fail(d.Boxes.Delete(ctx, in.Address, in.Upstream))
	})
	huma.Post(api, "/mailboxes/{address}/retry", func(ctx context.Context, in *AddressPath) (*struct{}, error) {
		return nil, fail(d.Boxes.Retry(ctx, in.Address))
	})
	huma.Post(api, "/mailboxes/{address}/sync", func(ctx context.Context, in *AddressPath) (*struct{}, error) {
		m, err := d.Store.Mailbox(ctx, in.Address)
		if err != nil {
			return nil, fail(err)
		}
		if !m.Active || m.Status != store.StatusReady {
			return nil, fail(mailboxes.ErrNotReady)
		}
		if !m.Sync {
			return nil, fail(mailboxes.ErrPaused)
		}
		go func() { _ = d.Syncer.One(context.WithoutCancel(ctx), in.Address, true) }()
		return nil, nil
	})
}

func registerAppPasswords(api huma.API, d Deps) {
	huma.Get(api, "/mailboxes/{address}/app-passwords", func(ctx context.Context, in *AddressPath) (*body[[]store.AppPassword], error) {
		list, err := d.Store.AppPasswords(ctx, in.Address)
		if err != nil {
			return nil, fail(err)
		}
		return &body[[]store.AppPassword]{list}, nil
	})
	type created struct {
		Password string `json:"password" doc:"Shown only once"`
	}
	huma.Post(api, "/mailboxes/{address}/app-passwords", func(ctx context.Context, in *struct {
		AddressPath
		Body struct {
			Name string `json:"name"`
		}
	}) (*body[created], error) {
		p, err := d.Boxes.AddAppPassword(ctx, in.Address, in.Body.Name)
		if err != nil {
			return nil, fail(err)
		}
		return &body[created]{created{p}}, nil
	})
	huma.Delete(api, "/mailboxes/{address}/app-passwords/{id}", func(ctx context.Context, in *struct {
		AddressPath
		ID int64 `path:"id"`
	}) (*struct{}, error) {
		return nil, fail(d.Store.DeleteAppPassword(ctx, in.Address, in.ID))
	})
}

// storedHere asks Dovecot about every active mailbox at once; nil when unknown.
func storedHere(ctx context.Context, d Deps, boxes []store.Mailbox) []*imap.Usage {
	out := make([]*imap.Usage, len(boxes))
	var wg sync.WaitGroup
	for i, m := range boxes {
		if !m.Active {
			continue
		}
		wg.Go(func() {
			u, err := d.Usage(ctx, m.Address)
			if err != nil {
				slog.Warn("cannot read mailbox usage", "mailbox", m.Address, "err", err)
				return
			}
			out[i] = &u
		})
	}
	wg.Wait()
	return out
}

func registerAliases(api huma.API, d Deps) {
	huma.Get(api, "/aliases", func(ctx context.Context, _ *struct{}) (*body[AliasList], error) {
		local, err := d.Store.Aliases(ctx)
		if err != nil {
			return nil, fail(err)
		}
		out := AliasList{Aliases: []Alias{}, Forwards: []Forward{}}
		for _, a := range local {
			out.Aliases = append(out.Aliases, Alias{a.Address, a.Mailbox})
		}
		fwd, err := d.Boxes.Forwards(ctx)
		if err != nil {
			out.UpstreamError = err.Error()
		}
		for _, f := range fwd {
			out.Forwards = append(out.Forwards, Forward{f.Email, append([]string{}, f.Destinations...)})
		}
		return &body[AliasList]{out}, nil
	})
	huma.Post(api, "/aliases", func(ctx context.Context, in *body[Alias]) (*struct{}, error) {
		return nil, fail(d.Boxes.CreateAlias(ctx, in.Body.Address, in.Body.Mailbox))
	})
	huma.Delete(api, "/aliases/{address}", func(ctx context.Context, in *AddressPath) (*struct{}, error) {
		return nil, fail(d.Boxes.DeleteAlias(ctx, in.Address))
	})
}

func registerForwards(api huma.API, d Deps) {
	huma.Post(api, "/forwards", func(ctx context.Context, in *body[Forward]) (*struct{}, error) {
		return nil, fail(d.Boxes.CreateForward(ctx, in.Body.Address, in.Body.Destinations))
	})
	huma.Put(api, "/forwards/{address}", func(ctx context.Context, in *struct {
		AddressPath
		Body struct {
			Destinations []string `json:"destinations"`
		}
	}) (*struct{}, error) {
		return nil, fail(d.Boxes.UpdateForward(ctx, in.Address, in.Body.Destinations))
	})
	huma.Delete(api, "/forwards/{address}", func(ctx context.Context, in *AddressPath) (*struct{}, error) {
		return nil, fail(d.Boxes.DeleteForward(ctx, in.Address))
	})
	huma.Post(api, "/forwards/{address}/alias", func(ctx context.Context, in *AddressPath) (*struct{}, error) {
		return nil, fail(d.Boxes.ConvertForward(ctx, in.Address))
	})
}

func registerSync(api huma.API, d Deps) {
	huma.Get(api, "/overview", func(ctx context.Context, _ *struct{}) (*body[Overview], error) {
		o := Overview{Client: d.Client, Domains: d.Domains, SyncInterval: int(d.Syncer.Interval / time.Second)}
		if q, err := d.MX.Quota(ctx); err == nil {
			o.QuotaUsed, o.QuotaLimit = q.Used, q.Limit
		}
		return &body[Overview]{o}, nil
	})
	huma.Get(api, "/dns", func(ctx context.Context, _ *struct{}) (*body[[]DomainDNS], error) {
		out := make([]DomainDNS, len(d.Domains))
		var wg sync.WaitGroup
		for i, domain := range d.Domains {
			wg.Go(func() {
				out[i] = DomainDNS{Domain: domain, Records: []dnscheck.Record{}}
				want, err := d.MX.DNS(ctx, domain)
				if err != nil {
					out[i].Error = err.Error()
					return
				}
				out[i].Records = dnscheck.Check(ctx, d.DNS, domain, want)
			})
		}
		wg.Wait()
		return &body[[]DomainDNS]{out}, nil
	})
	huma.Post(api, "/sync", func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		go d.Syncer.All(context.WithoutCancel(ctx))
		return nil, nil
	})
	huma.Get(api, "/daily", func(ctx context.Context, in *struct {
		TZ string `query:"tz" doc:"IANA time zone of the browser"`
	}) (*body[[]Day], error) {
		loc, err := time.LoadLocation(in.TZ)
		if err != nil {
			loc = time.UTC
		}
		now := time.Now().In(loc)
		first := time.Date(now.Year(), now.Month(), now.Day()-days+1, 0, 0, 0, 0, loc)
		moved, err := d.Store.Moved(ctx, first)
		if err != nil {
			return nil, fail(err)
		}
		count := map[string]int64{}
		for _, m := range moved {
			count[time.Unix(m[0], 0).In(loc).Format(time.DateOnly)] += m[1]
		}
		out := make([]Day, days)
		for i := range out {
			date := time.Date(first.Year(), first.Month(), first.Day()+i, 12, 0, 0, 0, loc).Format(time.DateOnly)
			out[i] = Day{date, count[date]}
		}
		return &body[[]Day]{out}, nil
	})
	huma.Get(api, "/sync-runs", func(ctx context.Context, _ *struct{}) (*body[[]store.SyncRun], error) {
		runs, err := d.Store.SyncRuns(ctx, 500)
		if err != nil {
			return nil, fail(err)
		}
		return &body[[]store.SyncRun]{runs}, nil
	})
}
