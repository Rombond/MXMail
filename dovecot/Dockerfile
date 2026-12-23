# Base images are pinned by digest; Dependabot updates them.
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
RUN apt-get update && apt-get install -y --no-install-recommends dovecot-imapd dovecot-sqlite \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd -g 5000 vmail && useradd -u 5000 -g vmail -d /srv/vmail -M vmail \
 && install -d -o vmail -g vmail /srv/vmail
COPY dovecot.conf /etc/dovecot/dovecot.conf
COPY start.sh /start.sh
CMD ["/start.sh"]
