DROP TABLE vulnerability_events;
DROP INDEX vulnerability_findings_open_severity_idx;
UPDATE vulnerability_findings SET close_reason = 'fixed' WHERE close_reason = 'not_assessed';
ALTER TABLE vulnerability_findings
    DROP CONSTRAINT vulnerability_findings_close_reason_check,
    ADD CONSTRAINT vulnerability_findings_close_reason_check
        CHECK (close_reason IN ('fixed', 'provider_disabled', 'node_removed')),
    DROP COLUMN closed_by_provider,
    DROP COLUMN fix_available,
    DROP COLUMN severity;
