package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Rombond/MXMail/backend/internal/mailboxes"
	"github.com/Rombond/MXMail/backend/internal/syncer"
)

// export is the output of scripts/mailcow-export.sh, read on standard input.
type export struct {
	MasterUser     string `json:"masterUser"`
	MasterPassword string `json:"masterPassword"`
	Mailboxes      []struct {
		Address          string `json:"address"`
		Hash             string `json:"hash"`
		UpstreamPassword string `json:"upstreamPassword"` // empty: Mailcow does not collect this mailbox
	} `json:"mailboxes"`
}

// migrate runs `import-mailcow` or `copy-mailcow`. Mailboxes are always named one by one, so nothing
// moves by accident.
func migrate(cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	create := fs.Bool("create", false, "import: create at MXRoute the mailboxes that Mailcow does not collect")
	host := fs.String("host", "", "copy: address of the Mailcow server")
	tlsName := fs.String("tls-name", "", "copy: name in its certificate (empty: not checked)")
	mirror := fs.Bool("mirror", false, "copy: also delete here what is gone from Mailcow (only while the MXRoute sync is paused)")
	_ = fs.Parse(args)
	if fs.NArg() == 0 {
		return errors.New("name at least one mailbox")
	}
	if cmd == "copy-mailcow" && *host == "" {
		return errors.New("-host is required")
	}
	var in export
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
		return fmt.Errorf("cannot read the export on standard input: %w", err)
	}
	b, err := open()
	if err != nil {
		return err
	}
	defer b.st.Close()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	svc := &mailboxes.Service{Store: b.st, MX: b.mx, Domains: b.domains}
	failed := 0
	for _, address := range fs.Args() {
		var msg string
		var err error
		if cmd == "import-mailcow" {
			msg, err = importOne(ctx, svc, in, address, *create)
		} else {
			msg, err = copyOne(ctx, b, in, address, *host, *tlsName, *mirror)
		}
		if err != nil {
			failed++
			msg = "FAILED: " + err.Error()
		}
		fmt.Printf("%s: %s\n", address, msg)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d failed", failed, fs.NArg())
	}
	return nil
}

func importOne(ctx context.Context, svc *mailboxes.Service, in export, address string, create bool) (string, error) {
	for _, m := range in.Mailboxes {
		if m.Address != address {
			continue
		}
		if m.UpstreamPassword != "" {
			return "imported, MXRoute sync paused", svc.ImportHash(ctx, address, m.UpstreamPassword, m.Hash)
		}
		if !create {
			return "", errors.New("Mailcow does not collect it from MXRoute; use -create to create it there")
		}
		return "created here and at MXRoute", svc.CreateHash(ctx, address, m.Hash, 1024)
	}
	return "", errors.New("not in the export")
}

func copyOne(ctx context.Context, b *base, in export, address, host, tlsName string, mirror bool) (string, error) {
	m, err := b.st.Mailbox(ctx, address)
	if err != nil {
		return "", fmt.Errorf("import it first: %w", err)
	}
	if mirror && m.Sync {
		return "", errors.New("-mirror would delete mail collected from MXRoute: pause its sync first")
	}
	if in.MasterUser == "" || in.MasterPassword == "" {
		return "", errors.New("the export has no master user")
	}
	from := syncer.Account{Host: host, TLSName: tlsName, User: address + "*" + in.MasterUser, Password: in.MasterPassword}
	n, err := syncer.Copy(ctx, from, syncer.Dovecot(b.dovecot, address, b.master), mirror)
	return fmt.Sprintf("%d messages copied", n), err
}
