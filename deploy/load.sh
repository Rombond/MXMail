#!/bin/bash
# For unreleased code: builds the images here and loads them on the server over ssh. Starts nothing.
# On the server, set MXMAIL_VERSION=local in .env, then docker compose up -d.
#   deploy/load.sh root@server
set -euo pipefail
host=${1:?usage: load.sh user@server}
cd "$(dirname "$0")/.."
docker build -q -t ghcr.io/rombond/mxmail:local .
docker build -q -t ghcr.io/rombond/mxmail-dovecot:local dovecot
docker build -q -t ghcr.io/rombond/mxmail-postfix:local postfix
docker save ghcr.io/rombond/mxmail:local ghcr.io/rombond/mxmail-dovecot:local ghcr.io/rombond/mxmail-postfix:local | gzip -1 |
  ssh -o RemoteCommand=none -o RequestTTY=no "$host" 'gunzip | docker load'
