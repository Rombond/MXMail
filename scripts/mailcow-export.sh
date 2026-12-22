#!/bin/bash
# Run on the Mailcow server. Read-only. Prints the JSON that `mxmail import-mailcow` and
# `mxmail copy-mailcow` read. IT CONTAINS PASSWORDS: pipe it, or keep it in a mode 600 file and
# delete it afterwards.
set -euo pipefail
PREFIX=${MAILCOW_PREFIX:-mailcowdockerized}
if [ -t 1 ]; then echo "refusing to print passwords on a terminal: use a pipe or a file" >&2; exit 1; fi

mailboxes=$(docker exec -i "$PREFIX-mysql-mailcow-1" sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -N -r -u"$MYSQL_USER" "$MYSQL_DATABASE"' <<'SQL'
SELECT JSON_OBJECT('address', m.username, 'hash', m.password, 'upstreamPassword',
  COALESCE((SELECT i.password1 FROM imapsync i WHERE i.user2 = m.username AND i.user1 = m.username AND i.active = 1 ORDER BY i.id LIMIT 1), ''))
FROM mailbox m WHERE m.active = 1 ORDER BY m.username;
SQL
)
# Mailcow creates this master user at each start of its Dovecot container.
master=$(docker exec "$PREFIX-dovecot-mailcow-1" cat /etc/sogo/sieve.creds)

MAILBOXES=$mailboxes MASTER=$master python3 -c '
import json, os
user, password = os.environ["MASTER"].strip().split(":", 1)
json.dump({"masterUser": user, "masterPassword": password,
           "mailboxes": [json.loads(l) for l in os.environ["MAILBOXES"].splitlines()]}, __import__("sys").stdout)'
