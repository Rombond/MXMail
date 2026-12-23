#!/bin/sh
# Started as root: give the data folder to an ordinary user, then become that user.
set -e
if [ "$(id -u)" = 0 ]; then
  # The database holds MXRoute passwords: only MXMail and group 5000 (Dovecot, Postfix) can enter.
  if [ -d /data ]; then chown 1000:5000 /data; chmod 750 /data; fi
  exec setpriv --reuid=1000 --regid=1000 --clear-groups "$@"
fi
exec "$@"
