-- Puppet agent packages and the target openvox-agent version
-- (add-openvox-agent-migration).
--
-- node_puppet_agents is the package each node's agent client last
-- reported providing its Puppet agent. An empty package is unknown:
-- reason says why (the client predates reporting it, the agent is not
-- installed by a package, or the platform does not report it).
CREATE TABLE node_puppet_agents (
    certname    TEXT PRIMARY KEY,
    package     TEXT NOT NULL DEFAULT '' CHECK (package IN ('', 'puppet-agent', 'openvox-agent')),
    version     TEXT NOT NULL DEFAULT '',
    collection  INT NOT NULL DEFAULT 0,
    reason      TEXT NOT NULL DEFAULT '',
    reported_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One console-wide target. An empty version is "the latest in the
-- collection". No row means no target has been set.
CREATE TABLE puppet_agent_target (
    id         BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    collection INT NOT NULL CHECK (collection IN (7, 8)),
    version    TEXT NOT NULL DEFAULT '' CHECK (version = '' OR version ~ '^[0-9]+\.[0-9]+\.[0-9]+$'),
    updated_by TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (version = '' OR split_part(version, '.', 1)::int = collection)
);
