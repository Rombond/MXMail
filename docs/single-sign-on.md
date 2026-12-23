# Single sign-on for the admin

The admin password can be replaced by a single sign-on portal in front of the admin, such as Authelia. The reverse proxy must send the signed-in user in `Remote-User` and a secret of your choice in `X-SSO-Secret`. Give the same secret to MXMail in `compose.yaml`, with `SSO_SECRET` under `environment`; make a long one with `openssl rand -hex 32`.

Example for Caddy:

    mail-admin.example.com {
        forward_auth authelia:9091 {
            uri /api/authz/forward-auth
            copy_headers Remote-User
        }
        reverse_proxy 192.168.1.10:8086 {
            header_up X-SSO-Secret the-same-secret
        }
    }
