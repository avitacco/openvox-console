-- The old form holds only a flat list of conditions named by dotted path.
-- A group whose rule is anything else stops the migration: dropping part
-- of a rule would change which nodes it matches, and so who may act on them.
CREATE FUNCTION pg_temp.flat_conditions(rule JSONB) RETURNS JSONB LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE
        WHEN rule IS NULL THEN '[]'::jsonb
        WHEN rule ? 'operator' THEN jsonb_build_array(rule)
        ELSE COALESCE(rule->'all', rule->'any')
    END
$$;

DO $$
DECLARE nested TEXT;
BEGIN
    SELECT string_agg(g.name, ', ' ORDER BY g.name) INTO nested
      FROM node_groups g
     WHERE pg_temp.flat_conditions(g.rule) IS NULL
        OR EXISTS (SELECT 1 FROM jsonb_array_elements(pg_temp.flat_conditions(g.rule)) c WHERE NOT c ? 'factPath');
    IF nested IS NOT NULL THEN
        RAISE EXCEPTION 'these node groups have rules the previous version cannot express, simplify or delete them first: %', nested;
    END IF;
END $$;

CREATE TABLE node_group_rule_conditions (
    id        BIGSERIAL PRIMARY KEY,
    group_id  BIGINT NOT NULL REFERENCES node_groups(id) ON DELETE CASCADE,
    fact_path TEXT NOT NULL,
    operator  TEXT NOT NULL,
    value     TEXT NOT NULL
);
INSERT INTO node_group_rule_conditions (group_id, fact_path, operator, value)
SELECT g.id, c.condition->>'factPath', c.condition->>'operator', COALESCE(c.condition->>'value', '')
  FROM node_groups g, jsonb_array_elements(pg_temp.flat_conditions(g.rule)) WITH ORDINALITY c(condition, position)
 ORDER BY g.id, c.position;

ALTER TABLE node_groups
    ADD COLUMN rule_match TEXT NOT NULL DEFAULT 'all'
        CONSTRAINT node_groups_rule_match_check CHECK (rule_match IN ('all', 'any'));
UPDATE node_groups SET rule_match = 'any' WHERE rule ? 'any';
ALTER TABLE node_groups DROP COLUMN rule;
