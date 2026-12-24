// Package autoconfig lets mail apps find the server settings from an address: Thunderbird and others with
// autoconfig, classic Outlook with Autodiscover. It is public, so it only tells the host and ports, and
// never whether a mailbox exists.
package autoconfig

import (
	"encoding/xml"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
)

type Settings struct {
	Host               string
	IMAPPort, SMTPPort int
	Domains            []string
}

func Register(r chi.Router, s Settings) {
	r.Get("/mail/config-v1.1.xml", s.mozilla)
	r.Get("/.well-known/autoconfig/mail/config-v1.1.xml", s.mozilla)
	r.Post("/autodiscover/autodiscover.xml", s.outlook)
	r.Post("/Autodiscover/Autodiscover.xml", s.outlook)
}

type server struct {
	Type     string `xml:"type,attr"`
	Hostname string `xml:"hostname"`
	Port     int    `xml:"port"`
	Socket   string `xml:"socketType"`
	Username string `xml:"username"`
	Auth     string `xml:"authentication"`
}

func (s Settings) mozilla(w http.ResponseWriter, r *http.Request) {
	_, domain, ok := strings.Cut(r.URL.Query().Get("emailaddress"), "@")
	if !ok { // the address is optional: fall back on the name that was asked
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		domain = strings.TrimPrefix(strings.ToLower(host), "autoconfig.")
	}
	domain = strings.ToLower(domain)
	if !slices.Contains(s.Domains, domain) {
		http.NotFound(w, r)
		return
	}
	type provider struct {
		ID       string `xml:"id,attr"`
		Domain   string `xml:"domain"`
		Name     string `xml:"displayName"`
		Short    string `xml:"displayShortName"`
		Incoming server `xml:"incomingServer"`
		Outgoing server `xml:"outgoingServer"`
	}
	write(w, struct {
		XMLName  xml.Name `xml:"clientConfig"`
		Version  string   `xml:"version,attr"`
		Provider provider `xml:"emailProvider"`
	}{Version: "1.1", Provider: provider{domain, domain, domain, domain,
		server{"imap", s.Host, s.IMAPPort, "SSL", "%EMAILADDRESS%", "password-cleartext"},
		server{"smtp", s.Host, s.SMTPPort, "STARTTLS", "%EMAILADDRESS%", "password-cleartext"},
	}})
}

const outlookSchema = "http://schemas.microsoft.com/exchange/autodiscover/outlook/responseschema/2006a"

func (s Settings) outlook(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Address string `xml:"Request>EMailAddress"`
	}
	if err := xml.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	address := strings.TrimSpace(in.Address)
	if _, domain, _ := strings.Cut(address, "@"); !slices.Contains(s.Domains, strings.ToLower(domain)) {
		http.NotFound(w, r)
		return
	}
	type protocol struct {
		Type, Server string
		Port         int
		LoginName    string
		SPA, SSL     string
		Encryption   string
		AuthRequired string
	}
	type account struct {
		AccountType, Action string
		Protocol            []protocol
	}
	type response struct {
		XMLName xml.Name
		Account account
	}
	write(w, struct {
		XMLName  xml.Name `xml:"http://schemas.microsoft.com/exchange/autodiscover/responseschema/2006 Autodiscover"`
		Response response
	}{Response: response{xml.Name{Space: outlookSchema, Local: "Response"}, account{"email", "settings", []protocol{
		{"IMAP", s.Host, s.IMAPPort, address, "off", "on", "SSL", "on"},
		{"SMTP", s.Host, s.SMTPPort, address, "off", "on", "TLS", "on"},
	}}}})
}

func write(w http.ResponseWriter, v any) {
	raw, err := xml.MarshalIndent(v, "", "  ")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write(append([]byte(xml.Header), raw...))
}
