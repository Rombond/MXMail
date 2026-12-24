package autoconfig

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestAutoconfig(t *testing.T) {
	r := chi.NewRouter()
	Register(r, Settings{"mail.example.com", 993, 587, []string{"example.com"}})
	const outlook = `<Autodiscover xmlns="http://schemas.microsoft.com/exchange/autodiscover/outlook/requestschema/2006"><Request><EMailAddress>%</EMailAddress></Request></Autodiscover>`
	for _, c := range []struct {
		method, url, address string
		code                 int
		want                 []string
	}{
		{"GET", "http://x/mail/config-v1.1.xml?emailaddress=bob@Example.com", "", 200, []string{`<incomingServer type="imap">`, "<port>993</port>", "%EMAILADDRESS%", "STARTTLS"}},
		{"GET", "http://autoconfig.example.com:80/mail/config-v1.1.xml", "", 200, []string{"mail.example.com"}},
		{"GET", "http://x/mail/config-v1.1.xml?emailaddress=bob@other.com", "", 404, nil},
		{"POST", "http://x/autodiscover/autodiscover.xml", "bob@example.com", 200, []string{"<LoginName>bob@example.com</LoginName>", "<Port>587</Port>", `<Response xmlns="` + outlookSchema + `">`}},
		{"POST", "http://x/autodiscover/autodiscover.xml", "a&lt;b@example.com", 200, []string{"a&lt;b@example.com"}},
		{"POST", "http://x/autodiscover/autodiscover.xml", "bob@other.com", 404, nil},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(c.method, c.url, strings.NewReader(strings.Replace(outlook, "%", c.address, 1))))
		if w.Code != c.code {
			t.Errorf("%s %s: %d", c.url, c.address, w.Code)
		}
		for _, s := range c.want {
			if !strings.Contains(w.Body.String(), s) {
				t.Errorf("%s: no %q in\n%s", c.url, s, w.Body)
			}
		}
	}
}
