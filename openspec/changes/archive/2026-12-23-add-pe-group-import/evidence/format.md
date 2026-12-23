# What the format was taken from (task 1.1)

No real export was available. The fixtures follow Puppet's documentation for
PE 2023.8, read on 2026-12-22 at help.puppet.com/pe/2023.8/topics/:

- `get_v1_groups.htm`: the keys of a group, three example groups, and the ids
  and names of PE's own groups. The examples are in the fixtures as printed.
- `forming_node_classifier_requests.htm`: the rule grammar. Operators are
  `= ~ > >= < <= <:`; a path is a string or a list starting `fact` or
  `trusted`, whose parts may be numbers; patterns are Java's; a value that
  is not a number fails a numeric comparison.
- `how_node_group_inheritance_works.htm`: a node must match the rules of the
  group and of its ancestors.
- `pe_infrastructure_node_group.htm`: that group has no nodes of its own and
  sets what its children inherit.
- `statically_add_nodes_to_a_node_group.htm`: a pin is a rule on the certname.
- `tips_for_specifying_parameter_and_variable_values.htm`: `$fact` and
  `${...}` are interpolated, `\$` is a plain dollar sign.
- `post_v1_groups.htm`: names are unique within an environment.

Not stated there, and assumed: a group without a rule has `rule` null or
absent; a pattern matches anywhere in the value (the documentation's example
matches certnames with `www`); PE's root is its own parent or has none.
