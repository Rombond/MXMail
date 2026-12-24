# Automatic setup of mail apps

MXMail answers the two common ways a mail app finds its settings from an address:

| Apps | Request |
|---|---|
| Thunderbird and others | `autoconfig.example.com/mail/config-v1.1.xml` |
| Classic Outlook | `autodiscover.example.com/autodiscover/autodiscover.xml`, over HTTPS |

The Apple Mail apps use neither: enter the settings by hand.

For each mail domain, point `autoconfig` and `autodiscover` to your reverse proxy in the DNS, and pass only these paths to MXMail, so the admin stays private. Example for Caddy:

    autoconfig.example.com, autodiscover.example.com {
        @setup path /mail/config-v1.1.xml /autodiscover/autodiscover.xml /Autodiscover/Autodiscover.xml
        handle @setup {
            reverse_proxy 192.168.1.10:8086
        }
        handle {
            respond 404
        }
    }

The answer holds `PUBLIC_HOST` and the ports (`PUBLIC_IMAP_PORT`, `PUBLIC_SMTP_PORT`), only for the domains in `MX_DOMAINS`. It never says whether a mailbox exists.
