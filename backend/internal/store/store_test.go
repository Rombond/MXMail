package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Postfix and Dovecot fail while mail.db is being written: syncs and sessions must leave it alone.
func TestActivityLeavesMailDBAlone(t *testing.T) {
	ctx, path := context.Background(), filepath.Join(t.TempDir(), "mail.db")
	s, err := Open(path)
	must(t, err)
	defer s.Close()
	must(t, s.InsertMailbox(ctx, Mailbox{Address: "a@example.com", Status: StatusReady}))
	before, err := os.ReadFile(path)
	must(t, err)

	must(t, s.RecordSync(ctx, SyncRun{Mailbox: "a@example.com", StartedAt: 100, Duration: 5, Error: "login"}, false))
	must(t, s.RecordSync(ctx, SyncRun{Mailbox: "a@example.com", StartedAt: time.Now().Unix(), Moved: 2}, true))
	must(t, s.AddSession(ctx, "h", time.Now().Add(time.Hour)))
	must(t, s.DeleteSession(ctx, "h"))
	after, err := os.ReadFile(path)
	must(t, err)
	if !bytes.Equal(before, after) { // SQLite counts every write in the file header
		t.Fatal("mail.db was written")
	}

	m, err := s.Mailbox(ctx, "a@example.com")
	must(t, err)
	all, err := s.Mailboxes(ctx)
	must(t, err)
	if m.LastSyncAt < 1000 || m.LastSyncError != "" || len(all) != 1 || all[0] != m {
		t.Fatalf("%+v %+v", m, all)
	}
	runs, err := s.SyncRuns(ctx, 10)
	must(t, err)
	if len(runs) != 1 || runs[0].Moved != 2 {
		t.Fatalf("%+v", runs)
	}

	must(t, s.DeleteMailbox(ctx, "a@example.com"))
	must(t, s.InsertMailbox(ctx, Mailbox{Address: "a@example.com", Status: StatusReady}))
	if m, _ := s.Mailbox(ctx, "a@example.com"); m.LastSyncAt != 0 {
		t.Fatalf("new mailbox has the sync of the deleted one: %+v", m)
	}
}

// Up to 0.3.0 everything was in mail.db.
func TestImportFromSingleFile(t *testing.T) {
	ctx, path := context.Background(), filepath.Join(t.TempDir(), "mail.db")
	old, err := openDB(path)
	must(t, err)
	must(t, migrate(old, "migrations", nil))
	_, err = old.Exec(`INSERT INTO mailbox(address, password_hash, upstream_password, quota_mb, status, created_at, last_sync_at, last_sync_error)
		VALUES('a@example.com','h','u',1,'ready',1,50,'login'), ('b@example.com','h','u',1,'ready',1,0,'');
		INSERT INTO sync_run VALUES(7,'a@example.com',40,10,3,'');
		INSERT INTO session VALUES('tok', 99999999999);`)
	must(t, err)
	must(t, old.Close())

	for range 2 { // the second start must not import again
		s, err := Open(path)
		must(t, err)
		all, err := s.Mailboxes(ctx)
		must(t, err)
		if len(all) != 2 || all[0].LastSyncAt != 50 || all[0].LastSyncError != "login" || all[1].LastSyncAt != 0 {
			t.Fatalf("%+v", all)
		}
		runs, err := s.SyncRuns(ctx, 10)
		must(t, err)
		if len(runs) != 1 || runs[0] != (SyncRun{7, "a@example.com", 40, 10, 3, ""}) {
			t.Fatalf("%+v", runs)
		}
		if !s.HasSession(ctx, "tok") {
			t.Fatal("session lost")
		}
		must(t, s.Close())
	}
}
