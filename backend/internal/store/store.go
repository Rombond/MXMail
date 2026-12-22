// Package store is the only code that touches the SQLite database. Dovecot and Postfix read
// the same file, so the journal stays in DELETE mode (WAL needs write access for readers).
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

var ErrNotFound = errors.New("not found")

const (
	StatusCreating = "creating"
	StatusReady    = "ready"
	StatusError    = "error"
	runsKept       = 90 * 24 * time.Hour
)

type Mailbox struct {
	Address, PasswordHash, UpstreamPassword string
	QuotaMB                                 int
	Active, Sync                            bool
	Status, Error                           string
	CreatedAt, LastSyncAt                   int64
	LastSyncError                           string
}

type AppPassword struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"createdAt"`
}

type Alias struct {
	Address, Mailbox string
	CreatedAt        int64
}

type SyncRun struct {
	ID        int64  `json:"id"`
	Mailbox   string `json:"mailbox"`
	StartedAt int64  `json:"startedAt" doc:"Unix seconds"`
	Duration  int64  `json:"duration" doc:"Seconds"`
	Moved     int    `json:"moved"`
	Error     string `json:"error"`
}

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	q := url.Values{"_pragma": {"busy_timeout(5000)", "journal_mode(DELETE)", "foreign_keys(1)"}, "_txlock": {"immediate"}}
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	for i := version; i < len(files); i++ {
		raw, err := migrations.ReadFile(files[i])
		if err != nil {
			return err
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err = tx.Exec(string(raw)); err == nil {
			_, err = tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1))
		}
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("%s: %w", files[i], err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

const mailboxCols = "address, password_hash, upstream_password, quota_mb, active, status, error, created_at, last_sync_at, last_sync_error, sync"

func scanMailbox(row interface{ Scan(...any) error }) (Mailbox, error) {
	var m Mailbox
	err := row.Scan(&m.Address, &m.PasswordHash, &m.UpstreamPassword, &m.QuotaMB, &m.Active, &m.Status, &m.Error, &m.CreatedAt, &m.LastSyncAt, &m.LastSyncError, &m.Sync)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return m, err
}

func (s *Store) Mailboxes(ctx context.Context) ([]Mailbox, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+mailboxCols+" FROM mailbox ORDER BY address")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Mailbox
	for rows.Next() {
		m, err := scanMailbox(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) Mailbox(ctx context.Context, address string) (Mailbox, error) {
	return scanMailbox(s.db.QueryRowContext(ctx, "SELECT "+mailboxCols+" FROM mailbox WHERE address = ?", address))
}

func (s *Store) InsertMailbox(ctx context.Context, m Mailbox) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO mailbox(address, password_hash, upstream_password, quota_mb, active, status, sync, created_at) VALUES(?,?,?,?,?,?,?,?)",
		m.Address, m.PasswordHash, m.UpstreamPassword, m.QuotaMB, m.Active, m.Status, m.Sync, time.Now().Unix())
	return err
}

func (s *Store) exec1(ctx context.Context, query string, args ...any) error {
	r, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetStatus(ctx context.Context, address, status, msg string, active bool) error {
	return s.exec1(ctx, "UPDATE mailbox SET status = ?, error = ?, active = ? WHERE address = ?", status, msg, active, address)
}
func (s *Store) SetActive(ctx context.Context, address string, active bool) error {
	return s.exec1(ctx, "UPDATE mailbox SET active = ? WHERE address = ?", active, address)
}
func (s *Store) SetSync(ctx context.Context, address string, on bool) error {
	return s.exec1(ctx, "UPDATE mailbox SET sync = ? WHERE address = ?", on, address)
}
func (s *Store) SetPasswordHash(ctx context.Context, address, hash string) error {
	return s.exec1(ctx, "UPDATE mailbox SET password_hash = ? WHERE address = ?", hash, address)
}
func (s *Store) SetQuota(ctx context.Context, address string, mb int) error {
	return s.exec1(ctx, "UPDATE mailbox SET quota_mb = ? WHERE address = ?", mb, address)
}
func (s *Store) DeleteMailbox(ctx context.Context, address string) error {
	return s.exec1(ctx, "DELETE FROM mailbox WHERE address = ?", address)
}

func (s *Store) AppPasswords(ctx context.Context, address string) ([]AppPassword, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, created_at FROM app_password WHERE mailbox = ? ORDER BY name", address)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AppPassword{}
	for rows.Next() {
		var a AppPassword
		if err := rows.Scan(&a.ID, &a.Name, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) InsertAppPassword(ctx context.Context, address, name, hash string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO app_password(mailbox, name, hash, created_at) VALUES(?,?,?,?)", address, name, hash, time.Now().Unix())
	return err
}

func (s *Store) DeleteAppPassword(ctx context.Context, address string, id int64) error {
	return s.exec1(ctx, "DELETE FROM app_password WHERE id = ? AND mailbox = ?", id, address)
}

func (s *Store) Aliases(ctx context.Context) ([]Alias, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT address, mailbox, created_at FROM alias ORDER BY address")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alias
	for rows.Next() {
		var a Alias
		if err := rows.Scan(&a.Address, &a.Mailbox, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) InsertAlias(ctx context.Context, address, mailbox string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO alias(address, mailbox, created_at) VALUES(?,?,?)", address, mailbox, time.Now().Unix())
	return err
}

func (s *Store) DeleteAlias(ctx context.Context, address string) error {
	return s.exec1(ctx, "DELETE FROM alias WHERE address = ?", address)
}

// RecordSync updates the mailbox and, when keep is set, adds a line to the history.
func (s *Store) RecordSync(ctx context.Context, r SyncRun, keep bool) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE mailbox SET last_sync_at = ?, last_sync_error = ? WHERE address = ?", r.StartedAt+r.Duration, r.Error, r.Mailbox); err != nil || !keep {
		return err
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO sync_run(mailbox, started_at, duration, moved, error) VALUES(?,?,?,?,?)", r.Mailbox, r.StartedAt, r.Duration, r.Moved, r.Error); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM sync_run WHERE started_at < ?", time.Now().Add(-runsKept).Unix())
	return err
}

func (s *Store) SyncRuns(ctx context.Context, limit int) ([]SyncRun, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, mailbox, started_at, duration, moved, error FROM sync_run ORDER BY id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SyncRun{}
	for rows.Next() {
		var r SyncRun
		if err := rows.Scan(&r.ID, &r.Mailbox, &r.StartedAt, &r.Duration, &r.Moved, &r.Error); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Moved lists when messages were moved since a date, as unix time and count.
func (s *Store) Moved(ctx context.Context, since time.Time) (out [][2]int64, _ error) {
	rows, err := s.db.QueryContext(ctx, "SELECT started_at, moved FROM sync_run WHERE started_at >= ? AND moved > 0", since.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r [2]int64
		if err := rows.Scan(&r[0], &r[1]); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) AddSession(ctx context.Context, hash string, expires time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM session WHERE expires_at < ?", time.Now().Unix()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO session VALUES(?,?)", hash, expires.Unix())
	return err
}

func (s *Store) HasSession(ctx context.Context, hash string) bool {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM session WHERE token_hash = ? AND expires_at > ?", hash, time.Now().Unix()).Scan(&n)
	return err == nil && n > 0
}

func (s *Store) DeleteSession(ctx context.Context, hash string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM session WHERE token_hash = ?", hash)
	return err
}
