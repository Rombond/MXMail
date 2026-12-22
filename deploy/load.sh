#!/bin/bash
# Builds the images here and loads them on the server over ssh. Starts nothing.
#   deploy/load.sh root@server
set -euo pipefail
host=${1:?usage: load.sh user@server}
cd "$(dirname "$0")/.."
docker build -q -t mxmail:local .
docker build -q -t mxmail-dovecot:local dovecot
docker build -q -t mxmail-postfix:local postfix
docker save mxmail:local mxmail-dovecot:local mxmail-postfix:local | gzip -1 |
  ssh -o RemoteCommand=none -o RequestTTY=no "$host" 'gunzip | docker load'
