package auth

import "testing"

func TestProxied(t *testing.T) {
	on, off := &Service{ProxySecret: "s"}, &Service{}
	for _, c := range []struct {
		s            *Service
		user, secret string
		want         bool
	}{{on, "a", "s", true}, {on, "", "s", false}, {on, "a", "", false}, {on, "a", "x", false}, {off, "a", "", false}} {
		if got := c.s.Proxied(c.user, c.secret); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
