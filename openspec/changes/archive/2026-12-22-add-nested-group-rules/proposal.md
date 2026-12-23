# Proposal

## Why

A node group's rule is a flat list matched by all or any of its conditions.
It cannot say "RHEL and (web or proxy)" or "not in this data centre" in one
group. Puppet Enterprise rules can, so PE groups cannot be brought over
faithfully until the console's can too.

## What Changes

- A rule can nest **all of**, **any of** and **not** groups of conditions.
- Conditions can match **trusted facts**, including the certname and
  certificate extensions whose names contain dots.
- The rule editor shows and edits nested groups.
- Existing rules keep their meaning, and API clients that send flat rules keep
  working.
- The shipped compose stack lets only openvoxserver and the console write to
  or read from openvoxdb. Until now any node certificate could, and could
  forge any fact.
- **Not included:** new comparison operators; matching on array elements.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `classifier`: nested rules and trusted-fact conditions, in matching, the API
  and the editor.

## Impact

- `internal/classifier` (types, matching, store, handlers, warnings), and what
  reads rules through it: classification, access scope, node counts, targets.
- One migration converting stored rules.
- API: groups gain `ruleTree`; `rule` and `ruleMatch` remain for flat rules.
- API: `POST /api/v1/groups/preview`.
- Guides `use/classify.md`, `install/containers.md`, `install/packages.md`.
- `docker-compose.yml`: openvoxdb's certificate allowlist.
- Needed by `add-pe-group-import`.
