-- Benchmark scans (add-benchmark-scans).
--
-- A profile is named as the node agent names it: the part of its ID that
-- the SCAP Security Guide's profiles do not share, such as cis_server_l1.

-- The nodes of a group are scanned for a profile every so many days.
CREATE TABLE benchmark_assignments (
    id            BIGSERIAL PRIMARY KEY,
    group_id      BIGINT NOT NULL REFERENCES node_groups (id) ON DELETE CASCADE,
    profile       TEXT NOT NULL CHECK (profile <> ''),
    interval_days INT NOT NULL CHECK (interval_days BETWEEN 1 AND 30),
    created_by    TEXT NOT NULL,
    updated_by    TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (group_id, profile)
);

-- What each node last said it can be scanned for. reason is why it cannot
-- be scanned at all, and empty when it can.
CREATE TABLE benchmark_nodes (
    certname       TEXT PRIMARY KEY,
    reason         TEXT NOT NULL DEFAULT '',
    os             TEXT NOT NULL DEFAULT '',
    expected       TEXT NOT NULL DEFAULT '',
    scanner        TEXT NOT NULL DEFAULT '',
    content_file   TEXT NOT NULL DEFAULT '',
    content_digest TEXT NOT NULL DEFAULT '',
    -- [{"name": ..., "title": ...}]
    profiles       JSONB NOT NULL DEFAULT '[]',
    checked_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- What a content's rules say. The texts hold values a profile sets, so
-- they are kept for each profile of each content.
CREATE TABLE benchmark_rule_sets (
    content_digest TEXT NOT NULL,
    profile        TEXT NOT NULL,
    stored_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (content_digest, profile)
);
CREATE TABLE benchmark_rules (
    content_digest TEXT NOT NULL,
    profile        TEXT NOT NULL,
    rule           TEXT NOT NULL,
    title          TEXT NOT NULL,
    severity       TEXT NOT NULL CHECK (severity IN ('high', 'medium', 'low', 'info', 'unknown')),
    description    TEXT NOT NULL DEFAULT '',
    rationale      TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (content_digest, profile, rule),
    FOREIGN KEY (content_digest, profile) REFERENCES benchmark_rule_sets ON DELETE CASCADE
);

-- The latest finished scan of each node for each profile. outcomes has
-- every rule with the scanner's own word; failed_rules and gaps repeat the
-- few of them that figures over many nodes are made from.
CREATE TABLE benchmark_results (
    certname        TEXT NOT NULL,
    profile         TEXT NOT NULL,
    job_id          BIGINT REFERENCES jobs (id) ON DELETE SET NULL,
    scanned_at      TIMESTAMPTZ NOT NULL,
    scanner         TEXT NOT NULL DEFAULT '',
    content_file    TEXT NOT NULL DEFAULT '',
    content_version TEXT NOT NULL DEFAULT '',
    content_digest  TEXT NOT NULL,
    passed          INT NOT NULL,
    failed          INT NOT NULL,
    errors          INT NOT NULL,
    unknown         INT NOT NULL,
    not_checked     INT NOT NULL,
    not_applicable  INT NOT NULL,
    other           INT NOT NULL,
    score           DOUBLE PRECISION,
    failed_rules    TEXT[] NOT NULL,
    gaps            JSONB NOT NULL,
    outcomes        JSONB NOT NULL,
    PRIMARY KEY (certname, profile)
);
CREATE INDEX benchmark_results_profile_idx ON benchmark_results (profile);

-- The last time each node was scanned, or tried, for each profile: what
-- the interval counts from. A node is 'started' from when an automatic
-- scan takes it until it ends, so that no two instances take it.
CREATE TABLE benchmark_attempts (
    certname     TEXT NOT NULL,
    profile      TEXT NOT NULL,
    attempted_at TIMESTAMPTZ NOT NULL,
    state        TEXT NOT NULL CHECK (state IN ('started', 'done', 'failed')),
    job_id       BIGINT REFERENCES jobs (id) ON DELETE SET NULL,
    -- Why it failed.
    error        TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (certname, profile)
);

-- One row for each finished scan, for the trend. Kept 13 months.
CREATE TABLE benchmark_scans (
    certname        TEXT NOT NULL,
    profile         TEXT NOT NULL,
    scanned_at      TIMESTAMPTZ NOT NULL,
    content_version TEXT NOT NULL,
    content_digest  TEXT NOT NULL,
    passed          INT NOT NULL,
    failed          INT NOT NULL,
    gaps            INT NOT NULL,
    PRIMARY KEY (profile, scanned_at, certname)
);

-- A failing rule that is accepted, for a node or the nodes of a group,
-- until a date.
CREATE TABLE benchmark_exceptions (
    id         BIGSERIAL PRIMARY KEY,
    profile    TEXT NOT NULL,
    rule       TEXT NOT NULL,
    group_id   BIGINT REFERENCES node_groups (id) ON DELETE CASCADE,
    certname   TEXT,
    reason     TEXT NOT NULL CHECK (reason <> ''),
    expires_at TIMESTAMPTZ NOT NULL,
    created_by TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((group_id IS NULL) <> (certname IS NULL))
);
CREATE INDEX benchmark_exceptions_profile_idx ON benchmark_exceptions (profile, rule);

ALTER TABLE jobs DROP CONSTRAINT jobs_kind_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_kind_check
    CHECK (kind IN ('run', 'task', 'plan', 'patch', 'codeplan', 'puppet_agent_upgrade', 'enroll', 'benchmark'));
