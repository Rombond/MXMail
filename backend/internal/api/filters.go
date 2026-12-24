package api

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Rombond/MXMail/backend/internal/mailboxes"
	"github.com/Rombond/MXMail/backend/internal/mxroute"
	"github.com/Rombond/MXMail/backend/internal/postfix"
)

type Spam struct {
	Score   int      `json:"score" doc:"MXRoute deletes mail from this score on"`
	Allowed []string `json:"allowed"`
	Blocked []string `json:"blocked"`
}

// DomainFilters is what MXRoute does with mail before it reaches a mailbox.
type DomainFilters struct {
	Domain   string            `json:"domain"`
	CatchAll *mxroute.CatchAll `json:"catchAll,omitempty" doc:"Missing when MXRoute did not answer"`
	Spam     *Spam             `json:"spam,omitempty" doc:"Missing when MXRoute did not answer"`
	Error    string            `json:"error"`
}

type domainPath struct {
	Domain string `path:"domain" maxLength:"253"`
}
type listPath struct {
	domainPath
	List string `path:"list" enum:"allowed,blocked"`
}

var spamLists = map[string]string{"allowed": mxroute.Whitelist, "blocked": mxroute.Blacklist}

func readSpam(ctx context.Context, mx *mxroute.Client, domain string) (*Spam, error) {
	var s Spam
	var errs [3]error
	var wg sync.WaitGroup
	wg.Go(func() { s.Score, errs[0] = mx.SpamScore(ctx, domain) })
	wg.Go(func() { s.Allowed, errs[1] = mx.SpamList(ctx, domain, mxroute.Whitelist) })
	wg.Go(func() { s.Blocked, errs[2] = mx.SpamList(ctx, domain, mxroute.Blacklist) })
	wg.Wait()
	if err := errors.Join(errs[:]...); err != nil {
		return nil, err
	}
	s.Allowed, s.Blocked = append([]string{}, s.Allowed...), append([]string{}, s.Blocked...)
	return &s, nil
}

func registerFilters(api huma.API, d Deps) {
	known := func(domain string) error {
		if !slices.Contains(d.Domains, domain) {
			return mailboxes.ErrInvalidAddress
		}
		return nil
	}
	huma.Get(api, "/filters", func(ctx context.Context, _ *struct{}) (*body[[]DomainFilters], error) {
		out := make([]DomainFilters, len(d.Domains))
		var wg sync.WaitGroup
		for i, domain := range d.Domains {
			wg.Go(func() {
				f := DomainFilters{Domain: domain}
				c, err := d.MX.CatchAll(ctx, domain)
				if err == nil {
					f.CatchAll = &c
				}
				spam, spamErr := readSpam(ctx, d.MX, domain)
				f.Spam = spam
				if err := errors.Join(err, spamErr); err != nil {
					f.Error = err.Error()
				}
				out[i] = f
			})
		}
		wg.Wait()
		return &body[[]DomainFilters]{out}, nil
	})
	huma.Put(api, "/filters/{domain}/catch-all", func(ctx context.Context, in *struct {
		domainPath
		Body mxroute.CatchAll
	}) (*struct{}, error) {
		if err := known(in.Domain); err != nil {
			return nil, fail(err)
		}
		v := in.Body
		if v.Type != "address" {
			v.Address = ""
		} else if !mailboxes.ValidAddress(v.Address) {
			return nil, fail(mailboxes.ErrInvalidAddress)
		}
		return nil, fail(d.MX.SetCatchAll(ctx, in.Domain, v))
	})
	huma.Put(api, "/filters/{domain}/spam-score", func(ctx context.Context, in *struct {
		domainPath
		Body struct {
			Score int `json:"score" minimum:"1" maximum:"50"`
		}
	}) (*struct{}, error) {
		if err := known(in.Domain); err != nil {
			return nil, fail(err)
		}
		return nil, fail(d.MX.SetSpamScore(ctx, in.Domain, in.Body.Score))
	})
	huma.Post(api, "/filters/{domain}/{list}", func(ctx context.Context, in *struct {
		listPath
		Body struct {
			Entry string `json:"entry" maxLength:"254"`
		}
	}) (*struct{}, error) {
		if err := known(in.Domain); err != nil {
			return nil, fail(err)
		}
		if !mailboxes.ValidSpamEntry(in.Body.Entry) {
			return nil, fail(mailboxes.ErrInvalidEntry)
		}
		err := d.MX.AddSpamEntry(ctx, in.Domain, spamLists[in.List], in.Body.Entry)
		if errors.Is(err, mxroute.ErrConflict) {
			err = mailboxes.ErrExists
		}
		return nil, fail(err)
	})
	huma.Delete(api, "/filters/{domain}/{list}/{entry}", func(ctx context.Context, in *struct {
		listPath
		Entry string `path:"entry" maxLength:"254"`
	}) (*struct{}, error) {
		if err := known(in.Domain); err != nil {
			return nil, fail(err)
		}
		if !mailboxes.ValidSpamEntry(in.Entry) {
			return nil, fail(mailboxes.ErrInvalidEntry)
		}
		err := d.MX.DeleteSpamEntry(ctx, in.Domain, spamLists[in.List], in.Entry)
		if errors.Is(err, mxroute.ErrNotFound) {
			err = nil
		}
		return nil, fail(err)
	})
}

type Queue struct {
	Messages []postfix.Message `json:"messages"`
	Error    string            `json:"error" doc:"Set when Postfix did not answer"`
}

func registerQueue(api huma.API, d Deps) {
	huma.Get(api, "/queue", func(ctx context.Context, _ *struct{}) (*body[Queue], error) {
		list, err := d.Queue(ctx)
		if err != nil {
			return &body[Queue]{Queue{[]postfix.Message{}, err.Error()}}, nil
		}
		return &body[Queue]{Queue{list, ""}}, nil
	})
}
