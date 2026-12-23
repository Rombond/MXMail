package imap

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestSum(t *testing.T) {
	got := sum([]string{"* LIST () \"/\" Junk\r\n", "* STATUS Junk (MESSAGES 6 SIZE 924460)\r\n", "* STATUS \"My (folder)\" (MESSAGES 2 SIZE 40)\r\n"})
	if got != (Usage{8, 924500}) {
		t.Fatal(got)
	}
}

// A scripted server: one message waiting, one arriving during IDLE, an expunge, then a renewal.
func TestWatch(t *testing.T) {
	cl, sv := net.Pipe()
	c := &Client{conn: cl, r: bufio.NewReader(cl)}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	idles := make(chan struct{}, 9)
	go func() {
		r := bufio.NewReader(sv)
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			tag, cmd, _ := strings.Cut(strings.TrimSpace(line), " ")
			switch {
			case cmd == `SELECT "INBOX.spam"`:
				_, _ = sv.Write([]byte("* 1 EXISTS\r\n" + tag + " OK\r\n"))
			case cmd == "IDLE":
				_, _ = sv.Write([]byte("+ idling\r\n"))
				if len(idles) == 0 {
					_, _ = sv.Write([]byte("* 1 EXPUNGE\r\n"))
					_, _ = sv.Write([]byte("* 1 EXISTS\r\n"))
				}
				idles <- struct{}{}
				if l, _ := r.ReadString('\n'); l == "DONE\r\n" {
					_, _ = sv.Write([]byte(tag + " OK\r\n"))
				}
			}
		}
	}()
	calls := 0
	go func() {
		for len(idles) < 3 && ctx.Err() == nil { // two renewals
			time.Sleep(5 * time.Millisecond)
		}
		cancel()
	}()
	time.AfterFunc(5*time.Second, cancel)
	_ = c.Watch(ctx, "INBOX.spam", 50*time.Millisecond, func() {}, func() { calls++ })
	if calls != 2 || len(idles) < 3 {
		t.Fatalf("calls=%d idles=%d", calls, len(idles))
	}
}
