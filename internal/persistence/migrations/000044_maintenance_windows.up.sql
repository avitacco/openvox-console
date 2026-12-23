-- Maintenance windows and blackouts (add-maintenance-windows).
--
-- A window says when the nodes of its node groups may ('maintenance') or
-- may not ('blackout') be changed. Its start is a local time in its own
-- time zone, so occurrences are computed by the application and never
-- stored: a stored instant would be wrong after a clock change.
CREATE TABLE maintenance_windows (
    id               BIGSERIAL PRIMARY KEY,
    name             TEXT NOT NULL UNIQUE,
    kind             TEXT NOT NULL CHECK (kind IN ('maintenance', 'blackout')),
    -- 'patch' limits the window to patch runs.
    covers           TEXT NOT NULL DEFAULT 'all' CHECK (covers IN ('all', 'patch')),
    time_zone        TEXT NOT NULL,
    recurrence       TEXT NOT NULL CHECK (recurrence IN ('weekly', 'monthly', 'once')),
    -- Weekly: every day it starts on. Monthly: the one weekday.
    weekdays         INT[] NOT NULL DEFAULT '{}',
    -- Monthly: which of that weekday in the month; -1 is the last.
    month_week       INT CHECK (month_week IN (1, 2, 3, 4, -1)),
    once_date        DATE,
    start_minute     INT NOT NULL CHECK (start_minute BETWEEN 0 AND 1439),
    duration_minutes INT NOT NULL CHECK (duration_minutes BETWEEN 15 AND 10080),
    created_by       TEXT NOT NULL,
    updated_by       TEXT NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (CASE recurrence
        WHEN 'weekly'  THEN cardinality(weekdays) BETWEEN 1 AND 7 AND month_week IS NULL AND once_date IS NULL
        WHEN 'monthly' THEN cardinality(weekdays) = 1 AND month_week IS NOT NULL AND once_date IS NULL
        ELSE cardinality(weekdays) = 0 AND month_week IS NULL AND once_date IS NOT NULL
    END)
);

-- RESTRICT: deleting a group must not silently lift a blackout from its
-- nodes, or leave a window attached to nothing.
CREATE TABLE maintenance_window_groups (
    window_id BIGINT NOT NULL REFERENCES maintenance_windows (id) ON DELETE CASCADE,
    group_id  BIGINT NOT NULL REFERENCES node_groups (id) ON DELETE RESTRICT,
    PRIMARY KEY (window_id, group_id)
);
CREATE INDEX maintenance_window_groups_group_idx ON maintenance_window_groups (group_id);

-- left_out: the nodes a query or group matched that a window kept out of
-- the job, with the window. override_reason: why the job was started
-- although a window was closed.
ALTER TABLE jobs ADD COLUMN left_out JSONB;
ALTER TABLE jobs ADD COLUMN override_reason TEXT;

-- A patch run can be scheduled, with its options.
ALTER TABLE scheduled_jobs ADD COLUMN patch_options JSONB;
ALTER TABLE scheduled_jobs DROP CONSTRAINT scheduled_jobs_kind_check;
ALTER TABLE scheduled_jobs ADD CONSTRAINT scheduled_jobs_kind_check CHECK (kind IN ('run', 'task', 'plan', 'patch'));
