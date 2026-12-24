// Package metrics serves Prometheus metrics. They name mailboxes, so they need a token, and a scrape never
// calls MXRoute.
package metrics

import (
	"bytes"
	"context"
	"crypto/subtle"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Rombond/MXMail/backend/internal/imap"
	"github.com/Rombond/MXMail/backend/internal/postfix"
	"github.com/Rombond/MXMail/backend/internal/store"
)

type Source struct {
	Version string
	Token   string // empty: metrics are off
	Store   *store.Store
	Usage   func(ctx context.Context, address string) (imap.Usage, error)
	Queue   func(ctx context.Context) ([]postfix.Message, error)
}

func (s Source) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.Token == "" {
		http.NotFound(w, r)
		return
	}
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.Token)) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second) // Prometheus gives up after 10
	defer cancel()
	boxes, err := s.Store.Mailboxes(ctx)
	if err != nil {
		slog.Error("metrics", "err", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	var b bytes.Buffer
	s.write(ctx, &b, boxes)
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write(b.Bytes())
}

func (s Source) write(ctx context.Context, b *bytes.Buffer, boxes []store.Mailbox) {
	head := func(name, help string) { fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name) }
	each := func(name, help string, value func(int, store.Mailbox) (int64, bool)) {
		head(name, help)
		for i, m := range boxes {
			if v, ok := value(i, m); ok {
				fmt.Fprintf(b, "%s{address=%q} %d\n", name, m.Address, v) // addresses are plain ASCII
			}
		}
	}
	flag := func(v bool) int64 {
		if v {
			return 1
		}
		return 0
	}

	head("mxmail_build_info", "Always 1, with the version of MXMail.")
	fmt.Fprintf(b, "mxmail_build_info{version=%q} 1\n", s.Version)
	count := map[string]int{}
	for _, m := range boxes {
		count[m.Status]++
	}
	head("mxmail_mailboxes", "Mailboxes by status.")
	for _, st := range []string{store.StatusCreating, store.StatusError, store.StatusReady} {
		fmt.Fprintf(b, "mxmail_mailboxes{status=%q} %d\n", st, count[st])
	}
	each("mxmail_mailbox_active", "1 when the mailbox is enabled.", func(_ int, m store.Mailbox) (int64, bool) { return flag(m.Active), true })
	each("mxmail_mailbox_sync_enabled", "1 when mail is collected from MXRoute.", func(_ int, m store.Mailbox) (int64, bool) { return flag(m.Sync), true })
	each("mxmail_mailbox_quota_bytes", "Quota at MXRoute, 0 when unlimited.", func(_ int, m store.Mailbox) (int64, bool) { return int64(m.QuotaMB) << 20, true })
	each("mxmail_mailbox_last_sync_timestamp_seconds", "End of the last sync. Missing before the first one.", func(_ int, m store.Mailbox) (int64, bool) { return m.LastSyncAt, m.LastSyncAt > 0 })
	each("mxmail_mailbox_last_sync_success", "1 when the last sync worked. Missing before the first one.", func(_ int, m store.Mailbox) (int64, bool) { return flag(m.LastSyncError == ""), m.LastSyncAt > 0 })

	usage := make([]*imap.Usage, len(boxes))
	var queue []postfix.Message
	var queueErr error
	var wg sync.WaitGroup
	for i, m := range boxes {
		if m.Active {
			wg.Go(func() {
				if u, err := s.Usage(ctx, m.Address); err == nil {
					usage[i] = &u
				}
			})
		}
	}
	wg.Go(func() { queue, queueErr = s.Queue(ctx) })
	wg.Wait()
	each("mxmail_mailbox_messages", "Messages stored here. Missing when Dovecot did not answer.", func(i int, _ store.Mailbox) (int64, bool) {
		if usage[i] == nil {
			return 0, false
		}
		return usage[i].Messages, true
	})
	each("mxmail_mailbox_used_bytes", "Size of the mail stored here. Missing when Dovecot did not answer.", func(i int, _ store.Mailbox) (int64, bool) {
		if usage[i] == nil {
			return 0, false
		}
		return usage[i].Bytes, true
	})
	head("mxmail_postfix_up", "1 when the Postfix queue could be read.")
	fmt.Fprintf(b, "mxmail_postfix_up %d\n", flag(queueErr == nil))
	if queueErr == nil {
		oldest := int64(0)
		for _, m := range queue {
			oldest = max(oldest, time.Now().Unix()-m.ArrivedAt)
		}
		head("mxmail_postfix_queue_messages", "Messages waiting to be sent.")
		fmt.Fprintf(b, "mxmail_postfix_queue_messages %d\n", len(queue))
		head("mxmail_postfix_queue_oldest_seconds", "Age of the oldest waiting message, 0 when there is none.")
		fmt.Fprintf(b, "mxmail_postfix_queue_oldest_seconds %d\n", oldest)
	}
}
