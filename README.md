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

You need Docker, a domain at MXRoute, and a name such as `mail.example.com` that points to your server. It runs on x64 and ARM (Raspberry Pi 4 or 5 with a 64-bit system, for example).

**1.** Create a `compose.yaml` file and change the values under `environment`:

```yaml
services:
  mxmail:
    image: ghcr.io/rombond/mxmail:latest
    container_name: mxmail
    restart: unless-stopped
    ports:
      - "8086:8080" # web admin
    environment:
      MX_HOST: "yourserver.mxrouting.net" # your MXRoute server
      MX_USERNAME: "youruser" # your DirectAdmin username
      MX_API_KEY: "your-key" # DirectAdmin > Login Keys. Write $$ for each $
      MX_DOMAINS: "example.com" # several: "example.com,example.org"
      PUBLIC_HOST: "mail.example.com" # name of this server, used by your mail apps
      ADMIN_PASSWORD: "change-me" # to sign in to the web admin
    volumes:
      - ./data:/data

  dovecot:
    image: ghcr.io/rombond/mxmail-dovecot:latest
    container_name: mxmail-dovecot
    restart: unless-stopped
    ports:
      - "993:993" # IMAP
    volumes:
      - ./data:/data:ro
      - ./mail:/srv/vmail # your mail
      # - /path/to/fullchain.pem:/tls/cert.pem:ro
      # - /path/to/privkey.pem:/tls/key.pem:ro

  postfix:
    image: ghcr.io/rombond/mxmail-postfix:latest
    container_name: mxmail-postfix
    restart: unless-stopped
    ports:
      - "587:587" # SMTP
    environment:
      MX_HOST: "yourserver.mxrouting.net" # same as above
    volumes:
      - ./data:/data:ro
      - spool:/var/spool/postfix # mail waiting to be sent
      # - /path/to/fullchain.pem:/tls/cert.pem:ro
      # - /path/to/privkey.pem:/tls/key.pem:ro

volumes:
  spool:
```

**2.** Start it:

```sh
docker compose up -d
```

**3.** Open `http://your-server:8086`, sign in with `ADMIN_PASSWORD`, and create a first mailbox. Its settings for your mail app are shown there.

> [!WARNING]
> MXMail **moves** mail: once a mailbox is handled here, its mail is deleted at MXRoute after being copied to your server. Try it with a new address before importing your real ones.

### Before you rely on it

- **Certificate**: mail apps show a warning until you use a real one. Uncomment the `/tls` lines, and restart `dovecot` and `postfix` after each renewal.
- **Backups**: back up the `mail` and `data` folders. They hold the only copy of your mail.
- **Admin page**: it is plain HTTP. Keep port 8086 on your private network, for example with `"192.168.1.10:8086:8080"`.

To update: `docker compose pull && docker compose up -d`.

## More

- [Moving from Mailcow](docs/mailcow.md)
- [Single sign-on for the admin](docs/single-sign-on.md)
- [Automatic setup of mail apps](docs/autoconfig.md)
- [Prometheus metrics](docs/metrics.md)
- [Translating MXMail](docs/translating.md): available in English and French, new languages welcome
- [Development, branches and releases](docs/development.md)

## Good to know

MXMail keeps connections open to MXRoute (IMAP IDLE) for the inbox and the spam folders, so new mail is moved within seconds, spam included. A full sync also runs every 5 minutes (`SYNC_INTERVAL`) as a safety net, for other folders and broken connections. The sync of a mailbox can be paused: its mail then waits at MXRoute.

App passwords are extra passwords for one mailbox, one per app or device. Each can be deleted on its own.

Forwards (mail sent on to other addresses) stay at MXRoute, which does the forwarding. The Aliases page lists, creates, edits and deletes them, including those made in the MXRoute panel. A forward to a mailbox handled here can be turned into an alias, so that the mailbox can also send as it.

The Filters page sets what MXRoute does before mail gets here: unknown addresses (catch-all), spam score, allowed and blocked senders. The Sync page shows mail still waiting to be sent.

## Known limits

- MXRoute mailbox passwords are stored in clear in the SQLite database, because Postfix and imapsync need them.
- An MXRoute key can reach every domain of the account. The app only touches the domains in `MX_DOMAINS`.
- Deleting a mailbox keeps its mail files on disk. Creating the same address again gives access to them.

## License

[MIT](LICENSE). The images also contain Dovecot, Postfix and imapsync, which keep their own licenses.
