# Moving from Mailcow

Two servers must never collect the same MXRoute mailbox, so an imported mailbox starts with its sync **paused**. Mailboxes are always named one by one.

    # On the Mailcow server, with scripts/mailcow-export.sh from this repository. Read-only. The output contains passwords: mode 600, delete it afterwards.
    (umask 077; ./mailcow-export.sh > export.json)

    # Keeps the current passwords. -create also creates at MXRoute a mailbox that Mailcow does not collect.
    docker compose exec -T mxmail mxmail import-mailcow user@example.com < export.json

    # Copies the mail and leaves Mailcow untouched. Run it as often as needed.
    docker compose exec -T mxmail mxmail copy-mailcow -host mailcow.example.com -tls-name mailcow.example.com user@example.com < export.json

`-mirror` also deletes here what is gone from Mailcow. Use it only before people start using the new server. At the switch: stop the Mailcow sync jobs, copy a last time, then turn on the sync in the admin. App passwords, calendars, contacts and Exchange ActiveSync are not migrated.
