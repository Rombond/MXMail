// Package dnscheck compares the public DNS records of a domain with what MXRoute expects.
package dnscheck

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/Rombond/MXMail/backend/internal/mxroute"
)

// Record states. "weak" works but should be stricter; "unknown" means the lookup failed.
const (
	OK      = "ok"
	Weak    = "weak"
	Missing = "missing"
	Wrong   = "wrong"
	Unknown = "unknown"
)

type Record struct {
	Kind     string   `json:"kind" enum:"mx,spf,dkim,dmarc"`
	Name     string   `json:"name"`
	Status   string   `json:"status" enum:"ok,weak,missing,wrong,unknown"`
	Found    []string `json:"found"`
	Expected []string `json:"expected"`
}

// Resolver is the part of net.Resolver used here (faked in tests).
type Resolver interface {
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// Public asks a given DNS server, so a local override cannot hide what the rest of the world sees.
func Public(server string) Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		d := net.Dialer{Timeout: 5 * time.Second}
		return d.DialContext(ctx, network, server)
	}}
}

func Check(ctx context.Context, r Resolver, domain string, want mxroute.DNS) []Record {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return []Record{checkMX(ctx, r, domain, want), checkSPF(ctx, r, domain, want), checkDKIM(ctx, r, domain, want), checkDMARC(ctx, r, domain)}
}

// failed fills the status when a lookup gave nothing to compare.
func failed(rec *Record, err error) bool {
	var dns *net.DNSError
	switch {
	case errors.As(err, &dns) && dns.IsNotFound:
		rec.Status = Missing
	case err != nil:
		rec.Status = Unknown
	case len(rec.Found) == 0:
		rec.Status = Missing
	default:
		return false
	}
	return true
}

func host(s string) string { return strings.ToLower(strings.TrimSuffix(s, ".")) }

func checkMX(ctx context.Context, r Resolver, domain string, want mxroute.DNS) Record {
	rec := Record{Kind: "mx", Name: domain, Found: []string{}, Expected: []string{}, Status: OK}
	for _, m := range want.MX {
		rec.Expected = append(rec.Expected, host(m.Hostname))
	}
	found, err := r.LookupMX(ctx, domain+".")
	for _, m := range found {
		rec.Found = append(rec.Found, host(m.Host))
	}
	if failed(&rec, err) {
		return rec
	}
	for _, h := range rec.Found {
		if !slices.Contains(rec.Expected, h) { // part of the mail goes elsewhere
			rec.Status = Wrong
		}
	}
	if rec.Status == OK && len(rec.Found) < len(rec.Expected) {
		rec.Status = Weak // no backup server
	}
	return rec
}

func txt(ctx context.Context, r Resolver, name, prefix string) (out []string, err error) {
	all, err := r.LookupTXT(ctx, name+".")
	out = []string{}
	for _, t := range all {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(t)), prefix) {
			out = append(out, t)
		}
	}
	return out, err
}

func checkSPF(ctx context.Context, r Resolver, domain string, want mxroute.DNS) Record {
	rec := Record{Kind: "spf", Name: domain, Expected: []string{want.SPF.Value}, Status: OK}
	var err error
	rec.Found, err = txt(ctx, r, domain, "v=spf1")
	if failed(&rec, err) {
		return rec
	}
	terms := strings.Fields(strings.ToLower(rec.Found[0]))
	for _, t := range strings.Fields(strings.ToLower(want.SPF.Value)) {
		if strings.HasPrefix(t, "include:") && !slices.Contains(terms, t) {
			rec.Status = Wrong
		}
	}
	switch {
	case len(rec.Found) > 1: // two SPF records make both invalid
		rec.Status = Wrong
	case rec.Status == OK && !slices.Contains(terms, "-all") && !slices.Contains(terms, "~all"):
		rec.Status = Weak
	}
	return rec
}

// tag reads one "k=v" of a DKIM or DMARC record, without quotes or spaces.
func tag(record, key string) string {
	clean := strings.NewReplacer(`"`, "", " ", "", "\t", "").Replace(record)
	for part := range strings.SplitSeq(clean, ";") {
		if k, v, ok := strings.Cut(part, "="); ok && strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}

func checkDKIM(ctx context.Context, r Resolver, domain string, want mxroute.DNS) Record {
	rec := Record{Kind: "dkim", Name: want.DKIM.Name + "." + domain, Expected: []string{want.DKIM.Value}, Status: OK}
	var err error
	rec.Found, err = r.LookupTXT(ctx, rec.Name+".")
	if rec.Found == nil {
		rec.Found = []string{}
	}
	if failed(&rec, err) {
		return rec
	}
	key := tag(want.DKIM.Value, "p")
	if key == "" || len(rec.Found) != 1 || tag(rec.Found[0], "p") != key {
		rec.Status = Wrong
	}
	return rec
}

func checkDMARC(ctx context.Context, r Resolver, domain string) Record {
	rec := Record{Kind: "dmarc", Name: "_dmarc." + domain, Expected: []string{"v=DMARC1; p=quarantine"}, Status: OK}
	var err error
	rec.Found, err = txt(ctx, r, rec.Name, "v=dmarc1")
	if failed(&rec, err) {
		return rec
	}
	switch policy := strings.ToLower(tag(rec.Found[0], "p")); {
	case len(rec.Found) > 1:
		rec.Status = Wrong
	case policy == "none":
		rec.Status = Weak
	case policy != "quarantine" && policy != "reject":
		rec.Status = Wrong
	}
	return rec
}
