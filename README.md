# MXMail

Light self-hosted mail stack for people whose mail goes through MXRoute. MXRoute receives and sends; your mail is stored at home and removed from MXRoute once it is safely on disk.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dashboard-dark.png">
  <img alt="MXMail home page: mailbox totals, messages collected per day, recent syncs and the list of mailboxes" src="docs/dashboard.png">
</picture>

Unofficial project, not affiliated with MXRoute. Young project: try it with a test mailbox first, and keep backups.

## How it works

```mermaid
flowchart TB
    subgraph receive["Receiving"]
        direction LR
        from(["Sender"]) --> mxin["<b>MXRoute</b><br/>receives the mail"]
        mxin ==>|"moved within seconds,<br/>then deleted at MXRoute"| dovecot[("<b>Dovecot</b><br/>stores it on your server")]
        dovecot -->|IMAP| read["Your mail apps"]
    end
    subgraph send["Sending"]
        direction LR
        write["Your mail apps"] -->|SMTP| postfix["<b>Postfix</b><br/>on your server"]
        postfix --> mxout["<b>MXRoute</b><br/>delivers the mail"]
        mxout --> to(["Recipient"])
    end
    receive ~~~ send
```

Three containers run on your server:

- **MXMail**: web admin (Go, Svelte 5, SQLite). It creates each address on your server and at MXRoute, and runs imapsync to move the mail
- **Dovecot**: stores the mail and serves it to your apps (IMAP)
- **Postfix**: takes the mail your apps send and passes it to MXRoute

Your server never receives mail straight from the internet. If it is down, new mail waits at MXRoute, within the mailbox quota.

## Getting started

### What you need

- A Linux server (amd64) with Docker Compose, that your phone and computer can reach: on your network, through a VPN, or from the internet.
- A domain that already works at MXRoute. MXRoute keeps receiving the mail, so your MX records stay as they are.
- A name for your server, such as `mail.example.com`, that points to it.
- An MXRoute key: in DirectAdmin, open **Login Keys** and create a key.

### Install

**1. Get the files**, on the server:

```sh
git clone https://github.com/Rombond/MXMail.git
cd MXMail/deploy
```

**2. Fill in your settings.** The first five lines are the ones to change; each is explained in the file.

```sh
cp .env.example .env
nano .env
```

**3. Prepare the data folder.** The script asks for your MXRoute key, creates the passwords and prints the admin password. Keep that password.

```sh
sudo ./prepare.sh
```

**4. Start.**

```sh
docker compose up -d
```

Open `http://<LAN_IP>:8086` and sign in with the admin password.

### First mailbox

> [!WARNING]
> MXMail **moves** mail. Once a mailbox is handled here, its mail is deleted at MXRoute after being copied to your server. Start with a new address, not your main one.

1. In **Mailboxes**, choose **New mailbox**. The address is created on your server and at MXRoute. Copy its password.
2. Send it a mail from another account. It shows up on the home page within seconds.
3. Add the account to your mail app:

| Setting | Value |
|---|---|
| Username | the full address |
| Incoming server (IMAP) | your `PUBLIC_HOST`, port 993, SSL/TLS |
| Outgoing server (SMTP) | your `PUBLIC_HOST`, port 587, STARTTLS, same username and password |

Your mail app warns about the certificate until you install a real one, see below.

When this works, use **Import** in **Mailboxes** to bring in the addresses you already have at MXRoute.

### Before you rely on it

- **Certificate**: set `TLS_CERT` and `TLS_KEY` in `.env` to a certificate for `PUBLIC_HOST`, for example from Let's Encrypt, then run `docker compose up -d`. After each renewal: `docker compose restart dovecot postfix`.
- **Backups**: back up the data folder (`deploy/data` by default). It holds the only copy of your mail.
- **Admin access**: the admin is plain HTTP. Keep it on your private network, or put an HTTPS reverse proxy in front.
- **Monitoring**: the `mxmail` container turns unhealthy after 15 minutes of failed or late syncs.

### Update

```sh
git pull
docker compose pull
docker compose up -d
```

## Collecting mail

MXMail keeps connections open to MXRoute (IMAP IDLE) for the inbox and the spam folders, so new mail is moved within seconds, spam included. A full sync also runs every `SYNC_INTERVAL` (5 min) as a safety net, for other folders and broken connections. The sync of a mailbox can be paused: its mail then waits at MXRoute.

App passwords are extra passwords for one mailbox, one per app or device. Each can be deleted on its own.

## Moving from Mailcow

Two servers must never collect the same MXRoute mailbox, so an imported mailbox starts with its sync **paused**. Mailboxes are always named one by one.

    # On the Mailcow server, read-only. The output contains passwords: mode 600, delete it afterwards.
    (umask 077; ./scripts/mailcow-export.sh > export.json)

    # Keeps the current passwords. -create also creates at MXRoute a mailbox that Mailcow does not collect.
    docker compose exec -T mxmail mxmail import-mailcow user@example.com < export.json

    # Copies the mail and leaves Mailcow untouched. Run it as often as needed.
    docker compose exec -T mxmail mxmail copy-mailcow -host mailcow.example.com -tls-name mailcow.example.com user@example.com < export.json

`-mirror` also deletes here what is gone from Mailcow. Use it only before people start using the new server. At the switch: stop the Mailcow sync jobs, copy a last time, then turn on the sync in the admin. App passwords, calendars, contacts and Exchange ActiveSync are not migrated.

## Single sign-on for the admin (optional)

The admin password can be replaced by a single sign-on portal in front of the admin, such as Authelia. The reverse proxy must send the signed-in user in `Remote-User` and the content of `data/sso-secret` in `X-SSO-Secret`. Example for Caddy:

    mail-admin.example.com {
        forward_auth authelia:9091 {
            uri /api/authz/forward-auth
            copy_headers Remote-User
        }
        reverse_proxy 192.168.1.10:8086 {
            header_up X-SSO-Secret the-content-of-sso-secret
        }
    }

## Development

`backend/` is the Go server, `frontend/` the Svelte app, `locales/` the texts. `make test` runs the checks. After an API change, `make generate` rebuilds the TypeScript types.

To build and run it on your computer, from the root of the repository. Ports are open on 127.0.0.1 only: admin 8085, IMAP 1993, SMTP 1587. Never handle the same mailbox here and on a server: both would empty it at MXRoute.

    cp .env.example .env                  # then fill it in
    mkdir -p -m 700 state                 # secrets, ignored by git
    nano state/mxroute-api-key            # paste the MXRoute key
    ./scripts/setup.sh
    docker compose up -d --build

The admin password is in `state/admin-pass`. `deploy/load.sh user@server` builds the images and loads them on a server, to try unreleased code there with `MXMAIL_VERSION=local`.

End-to-end tests use real MXRoute mailboxes. They need `TEST_ADDRESS` in `.env`, its MXRoute password in `state/upstream-pass`, and a password of your choice for the local side in `state/local-pass`.

    python3 scripts/test_admin.py         # creates then deletes a throwaway mailbox and alias
    python3 scripts/test_send.py          # auth checks and one real mail
    python3 scripts/test_migration.py     # instant sync, app passwords, pause, Mailcow import and copy
    python3 scripts/test_interrupt.py     # kills a sync midway, checks nothing is lost

## Branches and releases

Work goes to `develop` through pull requests; `master` holds the releases. CI runs on every pull request.

| Image | Content |
|---|---|
| `ghcr.io/rombond/mxmail` | admin and sync |
| `ghcr.io/rombond/mxmail-dovecot` | Dovecot |
| `ghcr.io/rombond/mxmail-postfix` | Postfix |

Tags: `:develop` after each push to `develop`, `:X.Y.Z`, `:X.Y` and `:latest` for releases. The images are amd64 only, because the imapsync image they build on is.

To release: open a pull request from `develop` to `master`, merge it with a merge commit, then tag `master`:

    git switch master && git pull
    git tag vX.Y.Z && git push origin vX.Y.Z

Release images are signed. To check one:

    cosign verify ghcr.io/rombond/mxmail:X.Y.Z \
      --certificate-oidc-issuer https://token.actions.githubusercontent.com \
      --certificate-identity-regexp '^https://github.com/Rombond/MXMail/\.github/workflows/release\.yml@refs/tags/v'

## Known limits

- MXRoute mailbox passwords are stored in clear in the SQLite database, because Postfix and imapsync need them.
- An MXRoute key can reach every domain of the account. The app only touches the domains in `MX_DOMAINS`.
- Deleting a mailbox keeps its mail files on disk. Creating the same address again gives access to them.
- The home server holds the only copy of the mail: back up the data folder.

## License

[MIT](LICENSE). The images also contain Dovecot, Postfix and imapsync, which keep their own licenses.
