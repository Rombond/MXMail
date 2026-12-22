#!/bin/sh
# Move everything from MXRoute to Dovecot. A source message is deleted only
# once it has been stored (or found already stored) on our side.
set -eu
: "${ADDRESS:?}" "${MX_HOST:?}"
HOST=$MX_HOST
exec imapsync \
  --host1 "$HOST" --port1 993 --ssl1 --user1 "$ADDRESS" --passfile1 /run/upstream-pass \
  --sslargs1 SSL_verify_mode=1 --sslargs1 "SSL_verifycn_name=$HOST" --sslargs1 SSL_verifycn_scheme=imap \
  --host2 dovecot --port2 993 --ssl2 --user2 "$ADDRESS*sync" --passfile2 /run/master-pass \
  --automap --f1f2 "INBOX.spam=Junk" --subscribeall \
  --delete1 --noreleasecheck --nolog --tmpdir /tmp --nofoldersizes --nofoldersizesatend "$@"
