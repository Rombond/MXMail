FROM debian:trixie-slim
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      postfix postfix-sqlite libsasl2-modules ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY main.cf master.cf relay_password.cf sender_login.cf /etc/postfix/
CMD ["sh", "-c", "postconf -e \"relayhost = [${MX_HOST:?}]:587\" && exec postfix start-fg"]
