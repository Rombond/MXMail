-- sync = 0: mail stays at MXRoute (a mailbox another server still collects).
ALTER TABLE mailbox ADD COLUMN sync INTEGER NOT NULL DEFAULT 1;
-- Random 130-bit passwords, so a plain SHA-256 is enough and Dovecot can look them up directly.
CREATE TABLE app_password (
  id         INTEGER PRIMARY KEY,
  mailbox    TEXT NOT NULL REFERENCES mailbox(address) ON DELETE CASCADE,
  name       TEXT NOT NULL,
  hash       TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL
);
