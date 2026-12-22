#!/bin/bash
# Generates local secrets, the test TLS certificate and the SQLite database.
# Needs state/upstream-pass (MXRoute mailbox password) to exist first.
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
[ -s .env ] || { echo "missing .env, see .env.example" >&2; exit 1; }
. ./.env
ADDRESS=${1:-$TEST_ADDRESS}
[ -s state/upstream-pass ] || { echo "missing state/upstream-pass" >&2; exit 1; }
mkdir -p state/db state/tls
[ -s state/local-pass ]  || openssl rand -hex 16 > state/local-pass
[ -s state/master-pass ] || openssl rand -hex 24 > state/master-pass
[ -s state/tls/key.pem ] || openssl req -x509 -newkey rsa:2048 -nodes -days 365 -subj /CN=localhost \
  -addext 'subjectAltName=DNS:localhost,DNS:dovecot,DNS:postfix' \
  -keyout state/tls/key.pem -out state/tls/cert.pem 2>/dev/null
echo "sync:{SHA512-CRYPT}$(openssl passwd -6 -stdin < state/master-pass)" > state/master-users
HASH="{SHA512-CRYPT}$(openssl passwd -6 -stdin < state/local-pass)" ADDRESS=$ADDRESS python3 - <<'PY'
import os, sqlite3
db = sqlite3.connect("state/db/mail.db")
db.execute("""CREATE TABLE IF NOT EXISTS mailbox(
  address TEXT PRIMARY KEY, password_hash TEXT NOT NULL,
  upstream_password TEXT NOT NULL, active INTEGER NOT NULL DEFAULT 1)""")
db.execute("INSERT OR REPLACE INTO mailbox VALUES(?,?,?,1)",
  (os.environ["ADDRESS"], os.environ["HASH"], open("state/upstream-pass").read().strip()))
db.commit()
PY
# Unprivileged daemons in the containers read these; state/ itself stays 0700.
chmod 755 state/db; chmod 644 state/db/mail.db state/master-users
