package metrics

import (
	"context"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rombond/MXMail/backend/internal/imap"
	"github.com/Rombond/MXMail/backend/internal/postfix"
	"github.com/Rombond/MXMail/backend/internal/store"
)

func TestMetrics(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.InsertMailbox(t.Context(), store.Mailbox{Address: "bob@example.com", QuotaMB: 2, Active: true, Sync: true, Status: store.StatusReady}); err != nil {
		t.Fatal(err)
	}
	var queueErr error
	s := Source{Version: "1.2.3", Store: st,
		Usage: func(context.Context, string) (imap.Usage, error) { return imap.Usage{Messages: 3, Bytes: 99}, nil },
		Queue: func(context.Context) ([]postfix.Message, error) { return []postfix.Message{{ArrivedAt: 1}}, queueErr }}
	get := func(auth string) (int, string) {
		r := httptest.NewRequest("GET", "/metrics", nil)
		r.Header.Set("Authorization", auth)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, _ := get("Bearer "); code != 404 {
		t.Fatal("on without a token", code)
	}
	s.Token = "secret"
	for _, bad := range []string{"", "Bearer ", "Bearer wrong"} {
		if code, body := get(bad); code != 401 || strings.Contains(body, "bob") {
			t.Fatal(bad, code, body)
		}
	}
	code, body := get("Bearer secret")
	for _, want := range []string{`mxmail_build_info{version="1.2.3"} 1`, `mxmail_mailboxes{status="ready"} 1`, `mxmail_mailbox_quota_bytes{address="bob@example.com"} 2097152`, `mxmail_mailbox_used_bytes{address="bob@example.com"} 99`, "mxmail_postfix_queue_messages 1\n", "mxmail_postfix_up 1"} {
		if code != 200 || !strings.Contains(body, want) {
			t.Errorf("no %q in\n%s", want, body)
		}
	}
	if strings.Contains(body, "last_sync_success{") {
		t.Error("a mailbox never synced must not report a result")
	}
	queueErr = errors.New("down")
	if _, body := get("Bearer secret"); !strings.Contains(body, "mxmail_postfix_up 0") || strings.Contains(body, "queue_messages") {
		t.Error(body)
	}
}
