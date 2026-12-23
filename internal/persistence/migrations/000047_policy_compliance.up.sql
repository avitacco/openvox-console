-- How long a node may go without a report before it counts as not
-- reporting. A single row.
CREATE TABLE policy_compliance_settings (
    id          BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    limit_hours INT NOT NULL DEFAULT 24 CHECK (limit_hours BETWEEN 1 AND 720)
);

INSERT INTO policy_compliance_settings DEFAULT VALUES;

-- The days recorded. It tells a day on which nothing was recorded, which
-- is a gap, from one on which there were no nodes; and its key lets only
-- one instance record a day.
CREATE TABLE policy_compliance_days (
    day      DATE PRIMARY KEY,
    taken_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Each node's state on each day, in UTC. The monthly partitions are made
-- by the console as it records, and dropped once they are too old.
CREATE TABLE policy_compliance_states (
    day      DATE NOT NULL,
    certname TEXT NOT NULL,
    state    TEXT NOT NULL CHECK (state IN ('compliant', 'corrected', 'pending', 'failed', 'not_reporting')),
    PRIMARY KEY (day, certname)
) PARTITION BY RANGE (day);
