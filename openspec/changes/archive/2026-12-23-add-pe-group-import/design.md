# Design

## Context

- PE returns its groups from `GET /classifier-api/v1/groups` as a JSON list:
  `id`, `name`, `parent`, `rule`, `classes`, `variables`, `config_data`,
  `environment`, `environment_trumps`, `description`, `deleted`.
- PE has no pins as such: a pinned node is an `["=", "name", certname]` clause
  in an outer `or`.
- PE reports an error when unrelated groups disagree. The console settles it
  by priority, which must be unique, so import has to choose priorities.
- Every PE group carries an environment, usually just `production`; the
  console's groups set one only when they mean to.

## Goals / Non-Goals

**Goals:** the same classification where the two models agree, and a named
finding wherever they do not.
**Non-Goals:** as listed in the proposal.

## Decisions

1. **Two requests, no stored upload.** Preview takes the file and choices and
   returns the plan with a digest of it and of the current groups. Import
   takes the same input and the digest, and refuses if either has changed.
   Exports can contain secrets in class parameters, so nothing is kept
   between the two and values are not logged. Uploads are limited to 20 MiB.

2. **Rules.** `and`, `or` and `not` map to the nested form; `fact` and
   `trusted` paths map to list paths; `name` maps to `trusted.certname`.
   Top-level `=` on `name` in an outer `or` becomes a pin. PE's patterns are
   Java's: one Go cannot compile (lookahead, backreference) is a **blocking**
   finding, since a guessed pattern would match the wrong nodes. The group
   must be excluded, or its rule replaced in the preview. So are patterns that
   compile in both and mean different things (`[a-z&&[^b]]`, `(?U)`, `\v`), the
   `<:` operator (array contains) and an array index in a fact path, neither of
   which the console has.

   A group **without a rule** holds no nodes in PE, yet its children do, and
   they inherit from it; "PE Infrastructure" is one. Here a group's nodes are
   within its parent's, so it would empty everything beneath it. It is given a
   rule and pins that match exactly the nodes its imported children match. A
   rule matching everyone would be shorter, but would give the group's classes
   to the whole fleet, and a role granted on it the whole fleet's access. The
   rule does not follow children added later, which its finding says.

3. **Hierarchy.** Groups go beneath a chosen parent, All Nodes by default. PE's
   root maps to the chosen parent; what it sets is offered as a separate group
   rather than merged into the console's All Nodes. Excluding a group excludes
   those beneath it.

4. **Priorities** are assigned above the highest in use, in tree order, with
   `environment_trumps` groups in a higher band. Pairs of unrelated groups
   that set the same thing differently and share a known node are findings:
   PE would report an error there, the console will pick one.

5. **Environments.** Imported when the group trumps, when it differs from its
   parent's, or when it is `agent-specified`. Otherwise left unset, which
   inherits the same value. A top-level group is compared with what the chosen
   parent gives, `production` if nothing does.

6. **Data.** `variables` become parameters. `config_data` `{class: {param: v}}`
   becomes keys `class::param`, held to the existing limits. Values using PE's
   interpolation syntax are findings: the console would send them literally.
   PE's `\$`, which escapes a dollar sign, becomes `$`, with a finding.
   Descriptions, which the console has no place for, are findings.
   Classes the environment does not define are warnings.

7. **Infrastructure groups**: "PE Infrastructure" and its descendants, and any
   group assigning `puppet_enterprise` classes, start unselected.

8. **Names** already in use are blocking until renamed in the preview. PE's
   are unique only within an environment, so two in one file can clash too.

9. **Effect on live nodes.** The preview compares each known node's
   classification before and after with the existing `Tree`, and lists nodes
   that change. Import takes effect at once, so this is confirmed explicitly.

10. **Permission.** `classifier:write`, held for the whole fleet: imported
    rules can reach any node.

## Risks / Trade-offs

- [PE's format differs between versions] -> fixtures come from the
  documentation and, if one can be obtained, a real export. Unknown fields are
  findings, not errors. Without a real export the feature is labelled as
  tested against the documented format only.
- [Nodes not yet reporting here cannot be compared] -> the preview says how
  many known nodes the comparison covered.
