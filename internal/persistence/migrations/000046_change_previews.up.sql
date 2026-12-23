-- Change previews (add-change-previews): what a change to Puppet code
-- would do to nodes, found by comparing catalogs. Whole catalogs are never
-- stored; what is here has had every secret removed.
CREATE TABLE change_previews (
    id             BIGSERIAL PRIMARY KEY,
    base           TEXT NOT NULL,
    candidate      TEXT NOT NULL,
    -- How the nodes were chosen: a query or a node group; NULL for a list.
    source         JSONB,
    node_count     INT NOT NULL,
    -- For a sample, how many nodes it was taken from.
    sampled_from   INT,
    status         TEXT NOT NULL DEFAULT 'queued'
                   CHECK (status IN ('queued', 'running', 'finished', 'cancelled', 'failed')),
    -- Why it failed.
    error          TEXT,
    created_by     TEXT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at     TIMESTAMPTZ,
    finished_at    TIMESTAMPTZ,
    -- Kept fresh by the instance running it, or waiting to.
    heartbeat_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- One preview runs at a time, whichever instances were asked.
CREATE UNIQUE INDEX change_previews_one_running ON change_previews ((true)) WHERE status = 'running';
CREATE INDEX change_previews_created_idx ON change_previews (created_at);

-- Each difference once, however many nodes have it. JSON, not JSONB: a
-- file's text can hold characters JSONB refuses.
CREATE TABLE change_preview_diffs (
    preview_id BIGINT NOT NULL REFERENCES change_previews (id) ON DELETE CASCADE,
    digest     TEXT NOT NULL,
    diff       JSON NOT NULL,
    resources  INT NOT NULL,
    -- The message, for a catalog that does not compile.
    error      TEXT,
    PRIMARY KEY (preview_id, digest)
);

CREATE TABLE change_preview_nodes (
    preview_id       BIGINT NOT NULL REFERENCES change_previews (id) ON DELETE CASCADE,
    certname         TEXT NOT NULL,
    -- broken: compiles in the base only. repaired: in the candidate only.
    -- failing: in neither. error: could not be compared.
    outcome          TEXT NOT NULL DEFAULT 'pending'
                     CHECK (outcome IN ('pending', 'broken', 'changed', 'repaired', 'failing', 'error', 'unchanged')),
    digest           TEXT,
    -- Parameters that differ only by the environment's own name.
    environment_only INT NOT NULL DEFAULT 0,
    unstable         JSON,
    not_compared     JSON,
    PRIMARY KEY (preview_id, certname),
    FOREIGN KEY (preview_id, digest) REFERENCES change_preview_diffs (preview_id, digest)
);
CREATE INDEX change_preview_nodes_digest_idx ON change_preview_nodes (preview_id, digest);
