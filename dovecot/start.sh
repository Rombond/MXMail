#!/bin/sh
set -e
# Unless they are mounted, the certificate and the master user are the ones MXMail makes on its first start.
link() {
  [ -e "$2" ] && return
  [ -e "$1" ] || echo "waiting for MXMail to create $1"
  until [ -e "$1" ]; do sleep 1; done
  mkdir -p "$(dirname "$2")"
  ln -sf "$1" "$2"
}
link /data/tls/cert.pem /tls/cert.pem
link /data/tls/key.pem /tls/key.pem
link /data/master-users /etc/dovecot/master-users
chown vmail:vmail /srv/vmail
exec dovecot -F
