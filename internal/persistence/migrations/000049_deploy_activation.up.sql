-- Whether each successful deploy's code went live: 'live' when every
-- Puppet server was told to load it, 'not_live' when one was not, and
-- NULL when that is not known - every deploy recorded before this, and
-- any made with no Puppet server configured. status is unchanged: a
-- deploy whose code is on disk succeeded either way.
--
-- activation_detail says why: each server's name, result and reason.
--
-- Nullable with no backfill, so the previous binary keeps working against
-- this schema.
ALTER TABLE deploys
    ADD COLUMN activation        TEXT CHECK (activation IN ('live', 'not_live')),
    ADD COLUMN activation_detail JSONB;

-- "Is this its environment's latest successful deploy?", asked of every
-- row of a deploy history page.
CREATE INDEX deploys_latest_success_idx ON deploys (environment, started_at DESC, id DESC)
    WHERE status = 'succeeded';
