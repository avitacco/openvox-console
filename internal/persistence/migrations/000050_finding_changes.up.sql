-- Severity and fix availability are derived from observations when read.
-- They are kept on the finding as well so that a change can be noticed,
-- and so that alert rules can be matched without joining observations.
ALTER TABLE vulnerability_findings
    ADD COLUMN severity TEXT NOT NULL DEFAULT 'unknown'
        CHECK (severity IN ('critical', 'high', 'medium', 'low', 'unknown')),
    ADD COLUMN fix_available BOOLEAN NOT NULL DEFAULT false,
    -- The provider whose report going away closed the finding: only it can
    -- later confirm that the vulnerability is fixed.
    ADD COLUMN closed_by_provider UUID REFERENCES vulnerability_providers (id) ON DELETE SET NULL,
    DROP CONSTRAINT vulnerability_findings_close_reason_check,
    ADD CONSTRAINT vulnerability_findings_close_reason_check
        CHECK (close_reason IN ('fixed', 'not_assessed', 'provider_disabled', 'node_removed'));

UPDATE vulnerability_findings f
SET severity = o.severity, fix_available = o.fix_available
FROM (
    SELECT o.certname, o.vuln_id, bool_or(o.fix_available) AS fix_available,
           (ARRAY['unknown', 'low', 'medium', 'high', 'critical'])[
               max(array_position(ARRAY['unknown', 'low', 'medium', 'high', 'critical'], o.severity))] AS severity
    FROM vulnerability_observations o
    JOIN vulnerability_providers p ON p.id = o.provider_id AND p.enabled
    GROUP BY o.certname, o.vuln_id
) o
WHERE o.certname = f.certname AND o.vuln_id = f.vuln_id AND f.status = 'open';

CREATE INDEX vulnerability_findings_open_severity_idx ON vulnerability_findings (severity, vuln_id) WHERE status = 'open';

-- One row per change to a finding, written with the change and emitted to
-- the audit log afterwards. Only filled while CONSOLE_AUDIT_FINDINGS is on.
CREATE TABLE vulnerability_events (
    id                BIGSERIAL PRIMARY KEY,
    event_id          UUID NOT NULL DEFAULT gen_random_uuid(),
    occurred_at       TIMESTAMPTZ NOT NULL,
    kind              TEXT NOT NULL CHECK (kind IN ('opened', 'reopened', 'changed', 'closed')),
    certname          TEXT NOT NULL,
    vuln_id           TEXT NOT NULL,
    severity          TEXT NOT NULL,
    fix_available     BOOLEAN NOT NULL,
    close_reason      TEXT,
    previous_severity TEXT,
    previous_fix      BOOLEAN,
    emitted_at        TIMESTAMPTZ
);

CREATE INDEX vulnerability_events_unemitted_idx ON vulnerability_events (id) WHERE emitted_at IS NULL;
CREATE INDEX vulnerability_events_emitted_at_idx ON vulnerability_events (emitted_at) WHERE emitted_at IS NOT NULL;
