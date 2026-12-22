CREATE TABLE mailbox (
  address           TEXT PRIMARY KEY,
  password_hash     TEXT NOT NULL,
  upstream_password TEXT NOT NULL,
  quota_mb          INTEGER NOT NULL,
  active            INTEGER NOT NULL DEFAULT 0,
  status            TEXT NOT NULL,               -- creating | ready | error
  error             TEXT NOT NULL DEFAULT '',
  created_at        INTEGER NOT NULL,
  last_sync_at      INTEGER NOT NULL DEFAULT 0,
  last_sync_error   TEXT NOT NULL DEFAULT ''
);
CREATE TABLE alias (
  address    TEXT PRIMARY KEY,
  mailbox    TEXT NOT NULL REFERENCES mailbox(address),
  created_at INTEGER NOT NULL
);
CREATE TABLE sync_run (
  id         INTEGER PRIMARY KEY,
  mailbox    TEXT NOT NULL,
  started_at INTEGER NOT NULL,
  duration   INTEGER NOT NULL,
  moved      INTEGER NOT NULL,
  error      TEXT NOT NULL
);
CREATE TABLE session (
  token_hash TEXT PRIMARY KEY,
  expires_at INTEGER NOT NULL
);
-- Read by Postfix: which login may send as an address, and how to relay it.
CREATE VIEW sender AS
  SELECT address, address AS owner, upstream_password FROM mailbox WHERE active = 1
  UNION ALL
  SELECT a.address, m.address, m.upstream_password FROM alias a JOIN mailbox m ON m.address = a.mailbox WHERE m.active = 1;
