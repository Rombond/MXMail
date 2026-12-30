// Command lockload writes to a throwaway database again and again, for scripts/test_locked.py.
//
//	lockload init|sync|admin <mail.db> [seconds]
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/Rombond/MXMail/backend/internal/store"
)

const address = "t@example.com"

func main() {
	s, err := store.Open(os.Args[2])
	check(err)
	defer s.Close()
	ctx := context.Background()
	if os.Args[1] == "init" {
		check(s.InsertMailbox(ctx, store.Mailbox{Address: address, PasswordHash: "{PLAIN}pw", UpstreamPassword: "up", Active: true, Status: store.StatusReady}))
		return
	}
	d, err := time.ParseDuration(os.Args[3] + "s")
	check(err)
	n := 0
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		n++
		if os.Args[1] == "sync" {
			check(s.RecordSync(ctx, store.SyncRun{Mailbox: address, StartedAt: time.Now().Unix(), Moved: 1}, true))
		} else {
			check(s.SetQuota(ctx, address, n))
		}
	}
	fmt.Println(n, "writes")
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
