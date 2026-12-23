#!/bin/sh
set -e
# Unless it is mounted, the certificate is the one MXMail makes on its first start.
link() {
  [ -e "$2" ] && return
  [ -e "$1" ] || echo "waiting for MXMail to create $1"
  until [ -e "$1" ]; do sleep 1; done
  mkdir -p "$(dirname "$2")"
  ln -sf "$1" "$2"
}
link /data/tls/cert.pem /tls/cert.pem
link /data/tls/key.pem /tls/key.pem
postconf -e "relayhost = [${MX_HOST:?}]:587"
exec postfix start-fg
