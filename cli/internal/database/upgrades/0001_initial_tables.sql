CREATE TABLE ads (
    id TEXT PRIMARY KEY,
    source TEXT NOT NULL,
    source_id TEXT NOT NULL,
    title TEXT NOT NULL,
    company TEXT NOT NULL,
    location TEXT NOT NULL DEFAULT '',
    published TEXT,
    deadline TEXT,
    url TEXT NOT NULL,
    description TEXT,
    label TEXT,
    summary TEXT,
    requires_master INTEGER NOT NULL DEFAULT 0,
    label_attempts INTEGER NOT NULL DEFAULT 0,
    description_attempts INTEGER NOT NULL DEFAULT 0,
    active INTEGER NOT NULL DEFAULT 1,
    is_programming_job INTEGER,
    display_title TEXT,
    role_type TEXT,
    technologies TEXT,
    requirements TEXT,
    assessment TEXT,
    assessment_version TEXT,
    classified_at TEXT,
    apply_url TEXT,
    apply_status TEXT,
    apply_checked_at TEXT,
    republished INTEGER NOT NULL DEFAULT 0,
    reported_at TEXT,
    category_listed INTEGER NOT NULL DEFAULT 1,
    dedup_key TEXT NOT NULL,
    first_seen TEXT NOT NULL,
    closed_at TEXT,
    closed_reason TEXT CHECK (closed_reason IN ('deadline', 'removed', 'filled'))
);
CREATE UNIQUE INDEX uq_ads_source_source_id ON ads (source, source_id);
CREATE INDEX ix_ads_dedup_key ON ads (dedup_key);
CREATE INDEX ix_ads_closed_at ON ads (closed_at) WHERE closed_at IS NOT NULL;
CREATE TABLE state (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
CREATE TABLE ad_actions (
    ad_id TEXT NOT NULL REFERENCES ads (id) ON DELETE CASCADE,
    action TEXT NOT NULL
        CHECK (action IN ('applied', 'skipped', 'not_for_me', 'show_anyway')),
    at TEXT NOT NULL,
    PRIMARY KEY (ad_id, action)
) WITHOUT ROWID;
CREATE TABLE applications (
    id INTEGER PRIMARY KEY,
    ad_id TEXT REFERENCES ads (id) ON DELETE SET NULL,
    company TEXT NOT NULL CHECK (length(trim(company)) > 0),
    role TEXT NOT NULL CHECK (length(trim(role)) > 0),
    place TEXT NOT NULL DEFAULT '',
    deadline TEXT,
    status TEXT NOT NULL DEFAULT 'waiting'
        CHECK (status IN ('waiting', 'interview', 'offer', 'accepted', 'rejected')),
    note TEXT NOT NULL DEFAULT '',
    applied_at TEXT NOT NULL,
    cv_name TEXT,
    removed_at TEXT
);
CREATE UNIQUE INDEX uq_applications_ad_id ON applications (ad_id) WHERE ad_id IS NOT NULL;
CREATE TABLE application_events (
    id INTEGER PRIMARY KEY,
    application_id INTEGER NOT NULL
        REFERENCES applications (id) ON DELETE CASCADE,
    at TEXT NOT NULL,
    text TEXT NOT NULL CHECK (length(text) <= 500)
);
CREATE INDEX ix_application_events_application ON application_events (application_id, at);
CREATE TABLE runs (
    id INTEGER PRIMARY KEY,
    started_at TEXT NOT NULL,
    finished_at TEXT,
    status TEXT NOT NULL
        CHECK (status IN ('running', 'completed', 'cancelled', 'failed')),
    ads_read INTEGER NOT NULL DEFAULT 0,
    new_ads INTEGER NOT NULL DEFAULT 0,
    matches INTEGER NOT NULL DEFAULT 0,
    hidden INTEGER NOT NULL DEFAULT 0,
    failed_sources TEXT NOT NULL DEFAULT '[]'
);
CREATE INDEX ix_runs_started_at ON runs (started_at);
CREATE TABLE usage_days (
    day TEXT PRIMARY KEY,
    calls INTEGER NOT NULL DEFAULT 0,
    input_tokens INTEGER NOT NULL DEFAULT 0,
    output_tokens INTEGER NOT NULL DEFAULT 0,
    cost_usd REAL NOT NULL DEFAULT 0,
    ads_read INTEGER NOT NULL DEFAULT 0,
    ads_checked INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
