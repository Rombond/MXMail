FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends dovecot-imapd dovecot-sqlite \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd -g 5000 vmail && useradd -u 5000 -g vmail -d /srv/vmail -M vmail \
 && install -d -o vmail -g vmail /srv/vmail
COPY dovecot.conf /etc/dovecot/dovecot.conf
CMD ["dovecot", "-F"]
