CREATE TABLE devices (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    public_key BLOB NOT NULL,
    paired_at TEXT NOT NULL,
    last_seen TEXT
);
