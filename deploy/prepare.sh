#!/bin/bash
# Run once as root, after filling in .env: creates the data folder, its secrets and a self-signed certificate.
# Existing files are kept, so it is safe to run again.
#   sudo ./prepare.sh                  asks for the MXRoute key
#   sudo ./prepare.sh < key-file       reads it from a file
set -euo pipefail
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] || { echo "run it as root: sudo ./prepare.sh" >&2; exit 1; }
[ -f .env ] || { echo "missing .env: copy .env.example to .env and fill it in" >&2; exit 1; }
setting() { sed -n "s/^$1=//p" .env | tail -n 1; }
dir=$(setting DATA_DIR); dir=${dir:-./data}
host=$(setting PUBLIC_HOST)
[ -n "$host" ] || { echo "PUBLIC_HOST is empty in .env" >&2; exit 1; }

umask 077
mkdir -p "$dir/db" "$dir/vmail" "$dir/tls"
cd "$dir"
if [ ! -s mxroute-api-key ]; then
  key=
  if [ -t 0 ]; then read -rsp "MXRoute key (hidden while you paste it): " key; echo; else read -r key || true; fi
  [ -n "$key" ] || { echo "no MXRoute key given" >&2; exit 1; }
  printf '%s\n' "$key" > mxroute-api-key
fi
[ -s admin-pass ]  || openssl rand -hex 16 > admin-pass
[ -s master-pass ] || openssl rand -hex 24 > master-pass
[ -s sso-secret ]  || openssl rand -hex 32 > sso-secret
[ -s tls/key.pem ] || openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -subj "/CN=$host" \
  -addext "subjectAltName=DNS:$host" -keyout tls/key.pem -out tls/cert.pem 2>/dev/null
echo "sync:{SHA512-CRYPT}$(openssl passwd -6 -stdin < master-pass)" > master-users
chown 1000:1000 . db mxroute-api-key admin-pass master-pass sso-secret # user of the mxmail container
chown 5000:5000 vmail # user "vmail" of the dovecot container
chmod 711 . # daemons in the containers go through it, nobody can list it
chmod 755 db
chmod 644 master-users # a hash, read by an unprivileged daemon

echo "Ready. Data folder: $PWD"
echo "Admin password: $(cat admin-pass)"
echo "Next: docker compose up -d"
