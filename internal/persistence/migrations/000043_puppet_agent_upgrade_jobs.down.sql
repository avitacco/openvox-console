DELETE FROM agent_requests WHERE kind = 'puppet_agent_upgrade';
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_kind_check;
ALTER TABLE agent_requests ADD CONSTRAINT agent_requests_kind_check CHECK (kind IN ('run', 'task', 'plan', 'patch', 'codeplan'));
-- These jobs cannot exist without their kinds: removed with their targets.
DELETE FROM jobs WHERE kind IN ('puppet_agent_upgrade', 'enroll');
ALTER TABLE jobs DROP CONSTRAINT jobs_kind_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_kind_check CHECK (kind IN ('run', 'task', 'plan', 'patch', 'codeplan'));
