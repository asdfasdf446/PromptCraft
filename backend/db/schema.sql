PRAGMA busy_timeout=3000;
PRAGMA journal_mode=WAL;
PRAGMA foreign_keys=ON;

CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    username      TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    created_at    INTEGER NOT NULL,
    last_login    INTEGER
);

CREATE TABLE IF NOT EXISTS world_checkpoints (
    slot INTEGER PRIMARY KEY CHECK (slot IN (0,1)),
    tick INTEGER NOT NULL,
    saved_at INTEGER NOT NULL,
    payload BLOB NOT NULL
);
