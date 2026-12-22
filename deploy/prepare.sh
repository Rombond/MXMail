#!/bin/bash
# Run once as root on the server, before the first start. Creates the data folder and its secrets.
# Existing files are kept, so it is safe to run again.
#   prepare.sh ${ROOT_STORAGE}/mxmail < mxroute-api-key
set -euo pipefail
dir=${1:?usage: prepare.sh <data folder> < mxroute-api-key}
umask 077
mkdir -p "$dir/db" "$dir/vmail"
cd "$dir"
[ -s mxroute-api-key ] || cat > mxroute-api-key
[ -s mxroute-api-key ] || { rm -f mxroute-api-key; echo "no MXRoute key on standard input" >&2; exit 1; }
[ -s admin-pass ]  || openssl rand -hex 16 > admin-pass
[ -s master-pass ] || openssl rand -hex 24 > master-pass
[ -s sso-secret ]  || openssl rand -hex 32 > sso-secret
echo "sync:{SHA512-CRYPT}$(openssl passwd -6 -stdin < master-pass)" > master-users
chown 1000:1000 . db mxroute-api-key admin-pass master-pass sso-secret # user of the mxmail container
chown 5000:5000 vmail # user "vmail" of the dovecot container
chmod 711 . # daemons in the containers go through it, nobody can list it
chmod 755 db
chmod 644 master-users # a hash, read by an unprivileged daemon
echo "ready: $dir"
