# Design

## Context

- `ownMatch` is the only place a rule is evaluated, and `Tree` the only
  caller, so classification, access scope and node counts all follow it.
- Paths are dotted strings split on `.`; certificate extension OIDs contain
  dots and cannot be addressed.
- Facts come from openvoxdb. Puppet's openvoxdb terminus submits `trusted`
  alongside facts, so `trusted.*` may already resolve; task 1.1 confirms it.
- Rules decide access scope as well as classes, so a matching mistake is a
  security problem, not only a configuration one.

## Goals / Non-Goals

**Goals:** express every PE rule shape; change no existing group's nodes.
**Non-Goals:** as listed in the proposal.

## Decisions

1. **A rule is a tree**: a node is `{all: [...]}`, `{any: [...]}`,
   `{not: node}` or a condition. It is stored as one JSONB value, replacing
   the flat rows. Limits: 10 levels, 500 conditions. Alternative: a second
   nullable column beside the flat rows - rejected, two sources of truth for
   something that grants access.

2. **Empty is still nobody.** An empty rule matches no node, and an empty
   `all`, `any` or `not` inside a tree is refused when saved, so negation can
   never turn an unfinished rule into "everyone".

3. **Missing facts.** A condition on a missing fact is false, except `!=`,
   which is true as it is today. `not` negates the result, so `not (os = X)`
   is true for a node without `os`. This matches PE. The editor says how many
   nodes match, which makes the effect visible.

4. **Preview.** `POST /api/v1/groups/preview` counts the nodes an unsaved rule
   would match, within the caller's scope. It needs `classifier:write`: with
   only `classifier:read` it would be a way to probe facts.

5. **Paths** gain a list form (`["trusted","extensions","1.3.6.1.4.1.34380.1.1.13"]`)
   beside the dotted one. `trusted.certname` is always available from the
   certname itself, so it works for a node with no facts yet.

6. **Trusted facts are only as trusted as openvoxdb's door.** Task 1.1 found
   that openvoxserver always replaces a `trusted` fact a node sends, but that
   openvoxdb without a certificate allowlist takes one straight from any node
   certificate (`evidence/trusted-facts.md`). The same request forges any fact
   of any node, so it already undermines flat rules. Decided with the user:
   offer extension conditions, set the allowlist in the compose files, and add
   the step to the install guides. `trusted.certname` is not affected: it is
   taken from the certname being judged, never from openvoxdb.

7. **API compatibility.** Reads always return `ruleTree`, and `rule` with
   `ruleMatch` only when the rule is flat. Writes accept either, or both when they
   say the same, so that a client may send back what it read. An
   update sending only `rule` to a group whose stored rule is nested is
   refused with 409, so an old client cannot flatten a rule it never saw.

8. **Regular expressions** stay Go's (RE2). A pattern it cannot compile is
   refused on save, as now.

## Risks / Trade-offs

- [Conversion changes who a group matches] -> a test evaluates generated flat
  rules and their converted trees against generated facts and requires the
  same answer; the migration itself is checked on a copy of real groups.
- [Down migration cannot express nested rules] -> it stops, naming the groups,
  rather than dropping conditions.

## Migration Plan

Convert in one transaction. Instances of the old version cannot read the new
form, so all instances stop for this upgrade; the release notes say so.
