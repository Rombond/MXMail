CREATE TABLE sync_state (
  mailbox    TEXT PRIMARY KEY,
  last_at    INTEGER NOT NULL,
  last_error TEXT NOT NULL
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
