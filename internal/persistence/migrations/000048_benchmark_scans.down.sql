DROP TABLE benchmark_exceptions, benchmark_scans, benchmark_attempts, benchmark_results,
    benchmark_rules, benchmark_rule_sets, benchmark_nodes, benchmark_assignments;
-- These jobs cannot exist without their kind: removed with their targets.
DELETE FROM jobs WHERE kind = 'benchmark';
ALTER TABLE jobs DROP CONSTRAINT jobs_kind_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_kind_check
    CHECK (kind IN ('run', 'task', 'plan', 'patch', 'codeplan', 'puppet_agent_upgrade', 'enroll'));
