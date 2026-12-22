package main

import (
	"testing"
	"time"

	"github.com/Rombond/MXMail/backend/internal/store"
)

func TestSyncProblems(t *testing.T) {
	now := time.Unix(100000, 0)
	ok := store.Mailbox{Active: true, Sync: true, Status: store.StatusReady, LastSyncAt: now.Unix() - 600}
	late, failed, paused, fresh := ok, ok, ok, ok
	late.LastSyncAt = now.Unix() - 1000
	failed.LastSyncError = "login"
	paused.Sync, paused.LastSyncError = false, "old"
	fresh.LastSyncAt, fresh.CreatedAt = 0, now.Unix()-60
	for name, c := range map[string]struct {
		box store.Mailbox
		bad bool
	}{"ok": {ok, false}, "late": {late, true}, "failed": {failed, true}, "paused": {paused, false}, "fresh": {fresh, false}} {
		if got := syncProblems([]store.Mailbox{c.box}, 5*time.Minute, now) != nil; got != c.bad {
			t.Errorf("%s: problem=%v", name, got)
		}
	}
}
