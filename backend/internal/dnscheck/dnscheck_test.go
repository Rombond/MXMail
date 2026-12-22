package dnscheck

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/Rombond/MXMail/backend/internal/mxroute"
)

type fake struct {
	mx  []string
	txt map[string][]string
	err error
}

func (f fake) LookupMX(context.Context, string) (out []*net.MX, _ error) {
	for _, h := range f.mx {
		out = append(out, &net.MX{Host: h})
	}
	return out, f.err
}
func (f fake) LookupTXT(_ context.Context, name string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	if v, ok := f.txt[name]; ok {
		return v, nil
	}
	return nil, &net.DNSError{IsNotFound: true}
}

func TestCheck(t *testing.T) {
	var want mxroute.DNS
	want.MX = []mxroute.MXHost{{Hostname: "a.mx"}, {Hostname: "b.mx"}}
	want.SPF.Value, want.DKIM.Name, want.DKIM.Value = "v=spf1 include:mx.com -all", "x._domainkey", `"v=DKIM1; k=rsa; p=ABC+/="`
	txt := func(spf, dkim, dmarc string) map[string][]string {
		return map[string][]string{"d.com.": {"other", spf}, "x._domainkey.d.com.": {dkim}, "_dmarc.d.com.": {dmarc}}
	}
	for name, c := range map[string]struct {
		r    fake
		want [4]string
	}{
		"good":    {fake{mx: []string{"B.mx.", "a.mx."}, txt: txt("v=spf1 include:mx.com -all", "v=DKIM1;k=rsa;p=ABC+/=", "v=DMARC1; p=reject")}, [4]string{OK, OK, OK, OK}},
		"weak":    {fake{mx: []string{"a.mx."}, txt: txt("v=spf1 include:mx.com ?all", "v=DKIM1;p=ABC+/=", "v=DMARC1; p=none")}, [4]string{Weak, Weak, OK, Weak}},
		"wrong":   {fake{mx: []string{"a.mx.", "evil."}, txt: txt("v=spf1 -all", "v=DKIM1;p=OLD", "v=DMARC1; p=maybe")}, [4]string{Wrong, Wrong, Wrong, Wrong}},
		"missing": {fake{}, [4]string{Missing, Missing, Missing, Missing}},
		"down":    {fake{err: errors.New("timeout")}, [4]string{Unknown, Unknown, Unknown, Unknown}},
	} {
		for i, rec := range Check(t.Context(), c.r, "d.com", want) {
			if rec.Status != c.want[i] {
				t.Errorf("%s %s: got %s, want %s", name, rec.Kind, rec.Status, c.want[i])
			}
		}
	}
}
