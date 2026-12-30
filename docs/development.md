# Development

`backend/` is the Go server, `frontend/` the Svelte app, `locales/` the texts (see [Translating](translating.md); new texts go in English and French). `make test` runs the checks. After an API change, `make generate` rebuilds the TypeScript types.

To build and run it on your computer, from the root of the repository. Ports are open on 127.0.0.1 only: admin 8085, IMAP 1993, SMTP 1587. Never handle the same mailbox here and on a server: both would empty it at MXRoute.

    cp .env.example .env                  # then fill it in
    mkdir -p -m 700 state                 # secrets, ignored by git
    nano state/mxroute-api-key            # paste the MXRoute key
    ./scripts/setup.sh
    docker compose up -d --build

The admin password is in `state/admin-pass`.

End-to-end tests use real MXRoute mailboxes. They need `TEST_ADDRESS` in `.env`, its MXRoute password in `state/upstream-pass`, and a password of your choice for the local side in `state/local-pass`.

    python3 scripts/test_admin.py         # creates then deletes a throwaway mailbox and alias
    python3 scripts/test_send.py          # auth checks and one real mail
    python3 scripts/test_migration.py     # instant sync, app passwords, pause, Mailcow import and copy
    python3 scripts/test_interrupt.py     # kills a sync midway, checks nothing is lost

This one needs only Docker and Go, no MXRoute account:

    python3 scripts/test_locked.py        # sends mail while the database is being written

## Branches and releases

Work goes to `develop` through pull requests; `master` holds the releases. CI runs on every pull request.

| Image | Content |
|---|---|
| `ghcr.io/rombond/mxmail` | admin and sync |
| `ghcr.io/rombond/mxmail-dovecot` | Dovecot |
| `ghcr.io/rombond/mxmail-postfix` | Postfix |

Tags: `:develop` after each push to `develop`, `:X.Y.Z`, `:X.Y` and `:latest` for releases. The images are built for amd64 and arm64.

To release: open a pull request from `develop` to `master`, merge it with a merge commit, then tag `master`:

    git switch master && git pull
    git tag vX.Y.Z && git push origin vX.Y.Z

Release images are signed. To check one:

    cosign verify ghcr.io/rombond/mxmail:X.Y.Z \
      --certificate-oidc-issuer https://token.actions.githubusercontent.com \
      --certificate-identity-regexp '^https://github.com/Rombond/MXMail/\.github/workflows/release\.yml@refs/tags/v'
