# MXMail

Light self-hosted mail stack for people whose mail goes through MXRoute. MXRoute receives and sends; mail is stored at home and removed from MXRoute once it is safely on disk.

Early prototype, not ready for real mailboxes. Unofficial project, not affiliated with MXRoute.

- **Dovecot**: IMAP and storage
- **Postfix**: authenticated submission, relayed through MXRoute
- **MXMail**: admin web app (Go, Svelte 5, shadcn-svelte, SQLite). It creates each address locally and at MXRoute, and runs imapsync to move mail

## Try it

Use a dedicated test mailbox: once a mailbox is created or imported, the sync **deletes** its mail at MXRoute after copying it. Ports are bound to 127.0.0.1: admin 8085, IMAPS 1993, submission 1587.

    cp .env.example .env                  # then fill it in
    mkdir -p -m 700 state                 # secrets, ignored by git
    # state/mxroute-api-key : MXRoute API key or DirectAdmin login key (mode 600)
    ./scripts/setup.sh
    docker compose up -d --build

Open http://localhost:8085. The generated admin password is in `state/admin-pass`.

## Development

`backend/` is the Go server, `frontend/` the Svelte app, `locales/` the texts. `make test` runs the checks. After an API change, `make generate` rebuilds the TypeScript types.

End-to-end tests use real MXRoute mailboxes. They need `TEST_ADDRESS` in `.env`, its MXRoute password in `state/upstream-pass`, and a password of your choice for the local side in `state/local-pass`.

    python3 scripts/test_admin.py         # creates then deletes a throwaway mailbox and alias
    python3 scripts/test_send.py          # auth checks and one real mail
    python3 scripts/test_interrupt.py     # kills a sync midway, checks nothing is lost

## Known limits

- MXRoute mailbox passwords are stored in clear in the SQLite database, because Postfix and imapsync need them.
- An MXRoute key can reach every domain of the account. The app only touches the domains in `MX_DOMAINS`.
- Deleting a mailbox keeps its mail files on disk. Creating the same address again gives access to them.
- The home server holds the only copy of the mail: back up the `vmail` volume and `state/`.
