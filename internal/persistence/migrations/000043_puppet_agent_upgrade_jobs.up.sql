-- Puppet agent upgrade runs and enroll jobs (add-openvox-agent-migration).
--
-- Both are batched jobs like a patch run: they report progress through
-- the job's and each target's heartbeat, and number their targets by
-- batch. Each node's result (the package before and after, or the
-- enrolled certname) is the target's result document, so no table of
-- their own is needed.
ALTER TABLE jobs DROP CONSTRAINT jobs_kind_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_kind_check
    CHECK (kind IN ('run', 'task', 'plan', 'patch', 'codeplan', 'puppet_agent_upgrade', 'enroll'));

-- An agent may ask for a Puppet agent upgrade run, for a person to approve.
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_kind_check;
ALTER TABLE agent_requests ADD CONSTRAINT agent_requests_kind_check
    CHECK (kind IN ('run', 'task', 'plan', 'patch', 'codeplan', 'puppet_agent_upgrade'));
