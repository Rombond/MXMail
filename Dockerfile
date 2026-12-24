# Base images are pinned by digest; Dependabot updates them.
# 1) build the Svelte SPA
FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS frontend
WORKDIR /app/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
COPY locales/ /app/locales/
RUN npm run build

# 2) build the Go binary with the SPA embedded
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS backend
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend /app/frontend/build ./internal/web/dist
ARG TARGETOS TARGETARCH
# Shown by the mxmail_build_info metric
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /mxmail ./cmd/mxmail

# 3) imapsync does the mail transfer. Its official image is amd64 only, but it is one Perl script that runs
# anywhere: take the script from there and its libraries from Debian (list from imapsync's INSTALL.Debian).
FROM --platform=linux/amd64 gilleslamiral/imapsync:latest@sha256:ece980cb0fd2806369975d2989a3e8d9fbf28d632cdd45a05961a1e511612ed5 AS imapsync

FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates procps \
      libauthen-ntlm-perl libclass-load-perl libcrypt-openssl-rsa-perl libdata-uniqid-perl libdigest-hmac-perl \
      libdist-checkconflicts-perl libencode-imaputf7-perl libfile-copy-recursive-perl libfile-tail-perl \
      libio-compress-perl libio-socket-inet6-perl libio-socket-ssl-perl libio-tee-perl libjson-webtoken-perl \
      libmail-imapclient-perl libmodule-scandeps-perl libnet-dbus-perl libnet-ssleay-perl libparse-recdescent-perl \
      libproc-processtable-perl libreadonly-perl libregexp-common-perl libsys-meminfo-perl libterm-readkey-perl \
      libunicode-string-perl liburi-perl libwww-perl \
 && rm -rf /var/lib/apt/lists/*
COPY --from=imapsync /usr/bin/imapsync /usr/bin/imapsync
COPY --from=backend /mxmail /usr/local/bin/mxmail
COPY docker-entrypoint.sh /usr/local/bin/
EXPOSE 8080
# Unhealthy after 15 min of failed or late syncs, so one network hiccup raises no alert.
HEALTHCHECK --interval=1m --timeout=10s --retries=15 CMD ["mxmail", "health"]
ENTRYPOINT ["docker-entrypoint.sh"]
CMD ["mxmail"]
