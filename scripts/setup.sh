#!/bin/bash
# Generates the missing local secrets and a self-signed TLS certificate in state/.
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
[ -s state/mxroute-api-key ] || { echo "missing state/mxroute-api-key" >&2; exit 1; }
mkdir -p state/db state/tls
[ -s state/admin-pass ]  || openssl rand -hex 16 > state/admin-pass
[ -s state/master-pass ] || openssl rand -hex 24 > state/master-pass
[ -s state/tls/key.pem ] || openssl req -x509 -newkey rsa:2048 -nodes -days 365 -subj /CN=localhost \
  -addext 'subjectAltName=DNS:localhost,DNS:dovecot,DNS:postfix' \
  -keyout state/tls/key.pem -out state/tls/cert.pem 2>/dev/null
echo "sync:{SHA512-CRYPT}$(openssl passwd -6 -stdin < state/master-pass)" > state/master-users
# Unprivileged daemons in the containers read these; state/ itself stays 0700.
chmod 700 state; chmod 755 state/db; chmod 644 state/master-users
