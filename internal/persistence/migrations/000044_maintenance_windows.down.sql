-- A schedule whose action is a patch run cannot exist without the column
-- that holds its options: such schedules are deleted, with their firings.
DELETE FROM scheduled_jobs WHERE kind = 'patch';
ALTER TABLE scheduled_jobs DROP CONSTRAINT scheduled_jobs_kind_check;
ALTER TABLE scheduled_jobs ADD CONSTRAINT scheduled_jobs_kind_check CHECK (kind IN ('run', 'task', 'plan'));
ALTER TABLE scheduled_jobs DROP COLUMN patch_options;
ALTER TABLE jobs DROP COLUMN override_reason;
ALTER TABLE jobs DROP COLUMN left_out;
DROP TABLE maintenance_window_groups;
DROP TABLE maintenance_windows;
