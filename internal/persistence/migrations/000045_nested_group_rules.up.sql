-- A node group's match rule becomes one tree of conditions
-- (add-nested-group-rules), in place of a flat list and a mode. NULL is no
-- rule, which matches no node.
ALTER TABLE node_groups ADD COLUMN rule JSONB;

UPDATE node_groups g
   SET rule = jsonb_build_object(g.rule_match, c.conditions)
  FROM (SELECT group_id,
               jsonb_agg(jsonb_build_object('factPath', fact_path, 'operator', operator, 'value', value) ORDER BY id) AS conditions
          FROM node_group_rule_conditions
         GROUP BY group_id) c
 WHERE c.group_id = g.id;

ALTER TABLE node_groups DROP COLUMN rule_match;
DROP TABLE node_group_rule_conditions;
