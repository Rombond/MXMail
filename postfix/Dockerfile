# Base images are pinned by digest; Dependabot updates them.
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      postfix postfix-sqlite libsasl2-modules ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd -g 5000 mxmail && usermod -aG mxmail postfix # may read /data
COPY main.cf master.cf relay_password.cf sender_login.cf /etc/postfix/
COPY start.sh /start.sh
CMD ["/start.sh"]
