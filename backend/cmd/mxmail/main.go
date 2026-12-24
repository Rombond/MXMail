// Command mxmail serves the admin UI and moves mail from MXRoute. `mxmail openapi` prints the API spec.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Rombond/MXMail/backend/internal/api"
	"github.com/Rombond/MXMail/backend/internal/auth"
	"github.com/Rombond/MXMail/backend/internal/autoconfig"
	"github.com/Rombond/MXMail/backend/internal/dnscheck"
	"github.com/Rombond/MXMail/backend/internal/imap"
	"github.com/Rombond/MXMail/backend/internal/mailboxes"
	"github.com/Rombond/MXMail/backend/internal/metrics"
	"github.com/Rombond/MXMail/backend/internal/mxroute"
	"github.com/Rombond/MXMail/backend/internal/postfix"
	"github.com/Rombond/MXMail/backend/internal/store"
	"github.com/Rombond/MXMail/backend/internal/syncer"
	"github.com/Rombond/MXMail/backend/internal/web"
)

// version is set by the Docker build.
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "openapi" {
		spec, err := api.Register(chi.NewRouter(), api.Deps{}).OpenAPI().MarshalJSON()
		if err != nil {
			panic(err)
		}
		fmt.Println(string(spec))
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "health" {
		if err := health(); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && (os.Args[1] == "import-mailcow" || os.Args[1] == "copy-mailcow") {
		if err := migrate(os.Args[1], os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		slog.Error("stopped", "err", err)
		os.Exit(1)
	}
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func secretFile(name, def string) (string, error) {
	path := env(name, def)
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(string(raw))
	if v == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return v, nil
}

// base is what both the server and the migration commands need.
type base struct {
	server, dovecot, master string
	domains                 []string
	mx                      *mxroute.Client
	st                      *store.Store
}

func open() (*base, error) {
	key, err := secret("MX_API_KEY", "/run/secrets/mxroute-api-key")
	if err != nil {
		return nil, err
	}
	server, user := os.Getenv("MX_HOST"), os.Getenv("MX_USERNAME")
	var domains []string
	for d := range strings.SplitSeq(os.Getenv("MX_DOMAINS"), ",") {
		if d = strings.ToLower(strings.TrimSpace(d)); d != "" {
			domains = append(domains, d)
		}
	}
	if server == "" || user == "" || len(domains) == 0 {
		return nil, errors.New("MX_HOST, MX_USERNAME and MX_DOMAINS are required")
	}
	db := env("DB_PATH", "/data/mail.db")
	master, err := masterPassword(filepath.Dir(db))
	if err != nil {
		return nil, err
	}
	st, err := store.Open(db)
	if err != nil {
		return nil, err
	}
	mx := &mxroute.Client{BaseURL: "https://api.mxroute.com", Server: server, Username: user, Key: key, Domains: domains, HTTP: &http.Client{Timeout: 30 * time.Second}}
	return &base{server, env("DOVECOT_HOST", "dovecot"), master, domains, mx, st}, nil
}

func run() error {
	password, err := secret("ADMIN_PASSWORD", "/run/secrets/admin-pass")
	if err != nil {
		return err
	}
	if password == "change-me" {
		return errors.New("ADMIN_PASSWORD is still the example: choose your own")
	}
	b, err := open()
	if err != nil {
		return err
	}
	defer b.st.Close()
	if err := prepare(filepath.Dir(env("DB_PATH", "/data/mail.db")), env("PUBLIC_HOST", "localhost"), b.master); err != nil {
		return err
	}
	server, domains, dovecot, master, st := b.server, b.domains, b.dovecot, b.master, b.st
	ssoSecret := strings.TrimSpace(os.Getenv("SSO_SECRET"))
	if ssoSecret == "" && os.Getenv("SSO_SECRET_FILE") != "" {
		if ssoSecret, err = secretFile("SSO_SECRET_FILE", ""); err != nil {
			return err
		}
	}
	metricsToken := strings.TrimSpace(os.Getenv("METRICS_TOKEN"))
	if metricsToken == "" && os.Getenv("METRICS_TOKEN_FILE") != "" {
		if metricsToken, err = secretFile("METRICS_TOKEN_FILE", ""); err != nil {
			return err
		}
	}
	interval, err := time.ParseDuration(env("SYNC_INTERVAL", "5m"))
	if err != nil {
		return fmt.Errorf("SYNC_INTERVAL: %w", err)
	}
	client := api.ClientSettings{Host: env("PUBLIC_HOST", "localhost")}
	if client.IMAPPort, err = strconv.Atoi(env("PUBLIC_IMAP_PORT", "993")); err != nil {
		return fmt.Errorf("PUBLIC_IMAP_PORT: %w", err)
	}
	if client.SMTPPort, err = strconv.Atoi(env("PUBLIC_SMTP_PORT", "587")); err != nil {
		return fmt.Errorf("PUBLIC_SMTP_PORT: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	sy := &syncer.Syncer{Store: st, Interval: interval, Move: syncer.Imapsync(server, dovecot, master), Watch: func(ctx context.Context, address, password, folder string, onReady, onMail func()) error {
		c, err := imap.Login(ctx, server, &tls.Config{MinVersion: tls.VersionTLS12}, address, password)
		if err != nil {
			return err
		}
		defer c.Close()
		return c.Watch(ctx, folder, 10*time.Minute, onReady, onMail)
	}}
	boxes := &mailboxes.Service{Store: st, MX: b.mx, Domains: domains, Sync: func(ctx context.Context, a string) error { return sy.One(ctx, a, true) }}

	usage := func(ctx context.Context, address string) (imap.Usage, error) {
		// Private Docker network, and the certificate names the public host: not verified, as with imapsync.
		c, err := imap.Login(ctx, dovecot, &tls.Config{InsecureSkipVerify: true}, address+"*sync", master)
		if err != nil {
			return imap.Usage{}, err
		}
		defer c.Close()
		return c.Usage()
	}

	queueAddr := net.JoinHostPort(env("POSTFIX_HOST", "postfix"), "10026")
	queue := func(ctx context.Context) ([]postfix.Message, error) { return postfix.Queue(ctx, queueAddr) }

	r := chi.NewRouter()
	r.Use(secureHeaders)
	api.Register(r, api.Deps{Store: st, Auth: &auth.Service{Store: st, Password: password, ProxySecret: ssoSecret}, Boxes: boxes, Syncer: sy, MX: b.mx, Domains: domains, Usage: usage, Queue: queue, Client: client, DNS: dnscheck.Public(env("DNS_SERVER", "1.1.1.1:53"))})
	r.Handle("/metrics", metrics.Source{Version: version, Token: metricsToken, Store: st, Usage: usage, Queue: queue})
	autoconfig.Register(r, autoconfig.Settings{Host: client.Host, IMAPPort: client.IMAPPort, SMTPPort: client.SMTPPort, Domains: domains})
	r.NotFound(web.Handler().ServeHTTP)

	srv := &http.Server{Addr: env("LISTEN", ":8080"), Handler: http.NewCrossOriginProtection().Handler(r), ReadHeaderTimeout: 10 * time.Second}
	synced := make(chan struct{})
	go func() {
		defer close(synced)
		waitFor(ctx, net.JoinHostPort(dovecot, "993"))
		go sy.WatchAll(ctx)
		sy.Loop(ctx)
	}()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	slog.Info("listening", "addr", srv.Addr, "domains", domains, "syncInterval", interval.String())
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-synced
	return nil
}

// waitFor gives another container up to a minute to start, so a restart does not look like a failed sync.
func waitFor(ctx context.Context, addr string) {
	for end := time.Now().Add(time.Minute); time.Now().Before(end) && ctx.Err() == nil; {
		if c, err := net.DialTimeout("tcp", addr, 2*time.Second); err == nil {
			c.Close()
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

func secureHeaders(next http.Handler) http.Handler {
	csp := "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; script-src 'self' " + strings.Join(web.ScriptHashes(), " ")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
