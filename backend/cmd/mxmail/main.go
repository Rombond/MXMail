// Command mxmail serves the admin UI and moves mail from MXRoute. `mxmail openapi` prints the API spec.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Rombond/MXMail/backend/internal/api"
	"github.com/Rombond/MXMail/backend/internal/auth"
	"github.com/Rombond/MXMail/backend/internal/dnscheck"
	"github.com/Rombond/MXMail/backend/internal/imap"
	"github.com/Rombond/MXMail/backend/internal/mailboxes"
	"github.com/Rombond/MXMail/backend/internal/mxroute"
	"github.com/Rombond/MXMail/backend/internal/store"
	"github.com/Rombond/MXMail/backend/internal/syncer"
	"github.com/Rombond/MXMail/backend/internal/web"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "openapi" {
		spec, err := api.Register(chi.NewRouter(), api.Deps{}).OpenAPI().MarshalJSON()
		if err != nil {
			panic(err)
		}
		fmt.Println(string(spec))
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

func run() error {
	key, err := secretFile("MX_API_KEY_FILE", "/run/secrets/mxroute-api-key")
	if err != nil {
		return err
	}
	password, err := secretFile("ADMIN_PASSWORD_FILE", "/run/secrets/admin-pass")
	if err != nil {
		return err
	}
	server, user := os.Getenv("MX_HOST"), os.Getenv("MX_USERNAME")
	var domains []string
	for d := range strings.SplitSeq(os.Getenv("MX_DOMAINS"), ",") {
		if d = strings.ToLower(strings.TrimSpace(d)); d != "" {
			domains = append(domains, d)
		}
	}
	if server == "" || user == "" || len(domains) == 0 {
		return errors.New("MX_HOST, MX_USERNAME and MX_DOMAINS are required")
	}
	interval, err := time.ParseDuration(env("SYNC_INTERVAL", "5m"))
	if err != nil {
		return fmt.Errorf("SYNC_INTERVAL: %w", err)
	}
	dovecot, masterFile := env("DOVECOT_HOST", "dovecot"), env("MASTER_PASSWORD_FILE", "/run/secrets/master-pass")
	master, err := secretFile("MASTER_PASSWORD_FILE", masterFile)
	if err != nil {
		return err
	}
	client := api.ClientSettings{Host: env("PUBLIC_HOST", "localhost")}
	if client.IMAPPort, err = strconv.Atoi(env("PUBLIC_IMAP_PORT", "993")); err != nil {
		return fmt.Errorf("PUBLIC_IMAP_PORT: %w", err)
	}
	if client.SMTPPort, err = strconv.Atoi(env("PUBLIC_SMTP_PORT", "587")); err != nil {
		return fmt.Errorf("PUBLIC_SMTP_PORT: %w", err)
	}
	st, err := store.Open(env("DB_PATH", "/data/mail.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	mx := &mxroute.Client{BaseURL: "https://api.mxroute.com", Server: server, Username: user, Key: key, Domains: domains, HTTP: &http.Client{Timeout: 30 * time.Second}}
	sy := &syncer.Syncer{Store: st, Interval: interval, Move: syncer.Imapsync(server, dovecot, masterFile)}
	boxes := &mailboxes.Service{Store: st, MX: mx, Domains: domains, Sync: func(ctx context.Context, a string) error { return sy.One(ctx, a, true) }}

	usage := func(ctx context.Context, address string) (imap.Usage, error) {
		// Private Docker network, and the certificate names the public host: not verified, as with imapsync.
		c, err := imap.Login(ctx, dovecot, &tls.Config{InsecureSkipVerify: true}, address+"*sync", master)
		if err != nil {
			return imap.Usage{}, err
		}
		defer c.Close()
		return c.Usage()
	}

	r := chi.NewRouter()
	r.Use(secureHeaders)
	api.Register(r, api.Deps{Store: st, Auth: &auth.Service{Store: st, Password: password}, Boxes: boxes, Syncer: sy, MX: mx, Domains: domains, Usage: usage, Client: client, DNS: dnscheck.Public(env("DNS_SERVER", "1.1.1.1:53"))})
	r.NotFound(web.Handler().ServeHTTP)

	srv := &http.Server{Addr: env("LISTEN", ":8080"), Handler: http.NewCrossOriginProtection().Handler(r), ReadHeaderTimeout: 10 * time.Second}
	synced := make(chan struct{})
	go func() { defer close(synced); sy.Loop(ctx) }()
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
