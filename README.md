# MXMail

Light self-hosted mail stack for people whose mail goes through MXRoute. MXRoute receives and sends; mail is stored at home and removed from MXRoute once it is safely on disk.

Early prototype, not ready for real mailboxes. Unofficial project, not affiliated with MXRoute.

- **Dovecot**: IMAP and storage
- **Postfix**: authenticated submission, relayed through MXRoute
- **imapsync**: moves mail from MXRoute to Dovecot
- **Admin UI** (planned): creates each address locally and at MXRoute

## Try it

Use a dedicated test mailbox: the sync **deletes** mail at MXRoute after copying it. Ports are bound to 127.0.0.1 (IMAPS 1993, submission 1587).

    cp .env.example .env                  # then fill it in
    mkdir -p -m 700 state                 # secrets, ignored by git
    # state/upstream-pass   : MXRoute password of the test mailbox (mode 600)
    # state/mxroute-api-key : MXRoute API key or DirectAdmin login key (mode 600)
    ./scripts/setup.sh
    docker compose up -d --build
    docker compose run --rm sync          # one sync

The generated local password is in `state/local-pass`.

## Tests

    python3 scripts/test_send.py          # auth checks and one real mail
    python3 scripts/test_interrupt.py     # kills a sync midway, checks nothing is lost
    python3 scripts/test_api_write.py     # creates then deletes a throwaway mailbox and alias

## Known limits

- The MXRoute mailbox password is stored in clear in the SQLite database, because Postfix has to read it to relay.
- An MXRoute key can reach every domain of the account. The API client only writes to the domains in `MX_DOMAINS`.
