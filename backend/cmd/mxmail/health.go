package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/Rombond/MXMail/backend/internal/store"
)

// health is the container health check: the admin and Dovecot answer, and each sync is recent and succeeded.
func health() error {
	_, port, err := net.SplitHostPort(env("LISTEN", ":8080"))
	if err != nil {
		return err
	}
	for _, addr := range []string{net.JoinHostPort("127.0.0.1", port), net.JoinHostPort(env("DOVECOT_HOST", "dovecot"), "993")} {
		c, err := net.DialTimeout("tcp", addr, 3*time.Second)
		if err != nil {
			return err
		}
		c.Close()
	}
	interval, err := time.ParseDuration(env("SYNC_INTERVAL", "5m"))
	if err != nil {
		return err
	}
	st, err := store.Open(env("DB_PATH", "/data/mail.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	boxes, err := st.Mailboxes(context.Background())
	if err != nil {
		return err
	}
	return syncProblems(boxes, interval, time.Now())
}

func syncProblems(boxes []store.Mailbox, interval time.Duration, now time.Time) error {
	var errs []error
	for _, m := range boxes {
		if !m.Active || !m.Sync || m.Status != store.StatusReady || interval <= 0 {
			continue
		}
		if m.LastSyncError != "" {
			errs = append(errs, fmt.Errorf("%s: %s", m.Address, m.LastSyncError))
		} else if last := max(m.LastSyncAt, m.CreatedAt); now.Sub(time.Unix(last, 0)) > 3*interval {
			errs = append(errs, fmt.Errorf("%s: no sync since %s", m.Address, time.Unix(last, 0).UTC().Format(time.RFC3339)))
		}
	}
	return errors.Join(errs...)
}
