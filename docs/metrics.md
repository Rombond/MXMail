# Prometheus metrics

Off by default. Set `METRICS_TOKEN` under `environment` of `mxmail` (make one with `openssl rand -hex 32`), or `METRICS_TOKEN_FILE` with the path of a file. Metrics are then at `/metrics`, for requests that carry the token: they name your mailboxes.

    scrape_configs:
      - job_name: mxmail
        authorization:
          credentials: the-same-token
        static_configs:
          - targets: ["192.168.1.10:8086"]

They cover the running version (`mxmail_build_info`), mailboxes (status, quota, last sync, messages and size stored here) and the Postfix queue (`mxmail_postfix_queue_messages`, `mxmail_postfix_queue_oldest_seconds`). A scrape never calls MXRoute.

The queue is read from the container named `postfix`, on port 10026. If you renamed that service, set `POSTFIX_HOST`. Never publish port 10026: it lists senders and recipients.
