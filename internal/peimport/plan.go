package peimport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/voxpupuli/enterprise-console/internal/classifier"
)

// RootGroupName is what the group holding the settings of PE's All Nodes
// group is called unless the caller names it.
const RootGroupName = "All Nodes (Puppet Enterprise)"

// Choices is what the caller decides about an import.
type Choices struct {
	// ParentID is the group the imported ones go beneath; nil is All Nodes.
	ParentID *int64 `json:"parentId"`
	// Groups holds choices by the group's id in the export.
	Groups map[string]Choice `json:"groups"`
}

// Choice is what the caller decides about one group.
type Choice struct {
	Include *bool  `json:"include"` // nil keeps the default
	Name    string `json:"name"`    // empty keeps PE's
	// Rule replaces the group's rule but not its pins. JSON null is no rule.
	Rule json.RawMessage `json:"rule"`
}

// Finding is something about a group that does not carry over exactly, or
// is worth knowing before importing it. Kind and the fields after Message
// are for a client that words it itself.
type Finding struct {
	GroupID  string   `json:"groupId"`
	Group    string   `json:"group"`
	Kind     string   `json:"kind"`
	Blocking bool     `json:"blocking"`
	Message  string   `json:"message"`
	Subject  string   `json:"subject,omitempty"`
	Detail   string   `json:"detail,omitempty"`
	Others   []string `json:"others,omitempty"`
	Count    int      `json:"count,omitempty"`
}

// PlannedGroup is one group of the export as it would be created. Classes,
// Variables and ConfigData are names only.
type PlannedGroup struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId,omitempty"` // in the export; empty at the top
	Depth    int    `json:"depth"`
	Name     string `json:"name"`
	PEName   string `json:"peName"`
	Selected bool   `json:"selected"`
	// LeftOut says why a group is not selected: choice, infrastructure or
	// parent.
	LeftOut      string           `json:"leftOut,omitempty"`
	Priority     int              `json:"priority,omitempty"`
	Environment  *string          `json:"environment,omitempty"`
	Classes      []string         `json:"classes"`
	Variables    []string         `json:"variables"`
	ConfigData   []string         `json:"configData"`
	Pins         []string         `json:"pins"`
	RuleTree     *classifier.Rule `json:"ruleTree"`
	RuleReplaced bool             `json:"ruleReplaced,omitempty"`
	Nodes        int              `json:"nodes"` // known nodes that would be in it
}

// Plan is what an import would do.
type Plan struct {
	Groups   []PlannedGroup `json:"groups"`
	Findings []Finding      `json:"findings"`
	Effect   Effect         `json:"effect"`
	// Digest identifies this plan and the groups the console had when it
	// was made.
	Digest string `json:"digest"`

	blocked bool
	// create are the selected groups, parents first, with negative ids that
	// their ParentIDs refer to.
	create []classifier.Group
	// existing is a digest of the console's groups the plan was made with.
	existing string
}

// planner holds the work of making one Plan.
type planner struct {
	plan    *Plan
	choices Choices
	groups  []*planned // in tree order
	byPE    map[*peGroup]*planned
}

type planned struct {
	pe    *peGroup
	above *planned // nil at the top
	out   PlannedGroup
	group classifier.Group
	// noRule marks a group PE gives no rule, whose rule here is made from
	// its children's.
	noRule bool
	isRoot bool
	trumps bool // it or a group above it
}

func (p *planner) find(g *planned, f Finding) {
	if !g.out.Selected {
		return
	}
	f.GroupID, f.Group = g.pe.id, g.out.Name
	p.plan.Findings = append(p.plan.Findings, f)
	p.plan.blocked = p.plan.blocked || f.Blocking
}

// makePlan works out what importing e with choices would do to a console
// that has the groups existing. check may be nil.
func makePlan(ctx context.Context, e *export, choices Choices, existing []classifier.Group, check classifier.ClassChecker) (*Plan, error) {
	parent, err := chosenParent(choices, existing)
	if err != nil {
		return nil, err
	}
	for id := range choices.Groups {
		if e.byID[id] == nil {
			return nil, fmt.Errorf("the choices name a group the file does not have: %s", id)
		}
	}
	p := &planner{
		plan: &Plan{Groups: []PlannedGroup{}, Findings: []Finding{}}, choices: choices, byPE: map[*peGroup]*planned{},
	}
	if e.root != nil && e.root.setsAnything() {
		p.add(e.root, nil)
	}
	for _, g := range e.top {
		p.add(g, nil)
	}
	for _, g := range e.orphans {
		p.add(g, nil)
	}

	p.names(existing)
	for _, g := range p.groups {
		p.contents(g)
	}
	for _, g := range e.orphans {
		p.find(p.byPE[g], Finding{Kind: "parent-missing", Blocking: true,
			Message: "its parent group is not in the file, so which nodes it may hold is not known: export the parent too, or leave this group out"})
	}
	p.rules()
	p.environments(parent, existing)
	p.priorities(existing)

	for i, g := range p.groups {
		g.group.ID = -int64(i + 1)
	}
	for _, g := range p.groups {
		if !g.out.Selected {
			continue
		}
		g.group.ParentID = &parent.ID
		if g.above != nil {
			g.group.ParentID = &g.above.group.ID
		}
		p.plan.create = append(p.plan.create, g.group)
	}
	p.checkClasses(ctx, existing, check)

	for _, g := range p.groups {
		p.plan.Groups = append(p.plan.Groups, g.out)
	}
	p.plan.existing = digest(existing)
	p.plan.Digest = digest(p.plan.create, parent.ID, p.plan.existing)
	return p.plan, nil
}

func digest(parts ...any) string {
	h := sha256.New()
	for _, part := range parts {
		_ = json.NewEncoder(h).Encode(part)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ErrParent refuses a parent that does not exist.
var ErrParent = errors.New("the group to import beneath does not exist")

func chosenParent(choices Choices, existing []classifier.Group) (classifier.Group, error) {
	for _, g := range existing {
		if choices.ParentID == nil && g.IsRoot || choices.ParentID != nil && g.ID == *choices.ParentID {
			return g, nil
		}
	}
	return classifier.Group{}, ErrParent
}

func isInfrastructure(g *peGroup) bool {
	if g.name == "PE Infrastructure" {
		return true
	}
	for _, classes := range []map[string]map[string]any{g.classes, g.configData} {
		for class := range classes {
			if class == "puppet_enterprise" || strings.HasPrefix(class, "puppet_enterprise::") {
				return true
			}
		}
	}
	return false
}

// add plans g and the groups beneath it, deciding which are selected.
func (p *planner) add(pe *peGroup, above *planned) {
	choice := p.choices.Groups[pe.id]
	g := &planned{pe: pe, above: above, isRoot: above == nil && (pe.id == rootID || pe.parent == "" || pe.parent == pe.id), trumps: pe.trumps}
	g.out = PlannedGroup{ID: pe.id, PEName: pe.name, Name: pe.name, Classes: []string{}, Variables: []string{}, ConfigData: []string{}, Pins: []string{}}
	if g.isRoot {
		g.out.Name = RootGroupName
	}
	if choice.Name != "" {
		g.out.Name = choice.Name
	}
	infrastructure := isInfrastructure(pe)
	switch {
	case above != nil && !above.out.Selected:
		g.out.LeftOut = "parent"
		if above.out.LeftOut == "infrastructure" {
			g.out.LeftOut = "infrastructure"
		}
	case choice.Include != nil && !*choice.Include:
		g.out.LeftOut = "choice"
	case choice.Include == nil && infrastructure:
		g.out.LeftOut = "infrastructure"
	default:
		g.out.Selected = true
	}
	if above != nil {
		g.out.ParentID, g.out.Depth = above.pe.id, above.out.Depth+1
		g.trumps = g.trumps || above.trumps
	}
	p.groups = append(p.groups, g)
	p.byPE[pe] = g
	if g.isRoot {
		return // its children are planned beside it
	}
	for _, child := range pe.children {
		p.add(child, g)
	}
}

func (p *planner) names(existing []classifier.Group) {
	taken := map[string]bool{}
	for _, g := range existing {
		taken[g.Name] = true
	}
	planned := map[string]int{}
	for _, g := range p.groups {
		if g.out.Selected {
			planned[g.out.Name]++
		}
	}
	for _, g := range p.groups {
		g.group.Name = g.out.Name
		switch {
		case strings.TrimSpace(g.out.Name) == "":
			p.find(g, Finding{Kind: "name-missing", Blocking: true, Message: "it has no name: give it one"})
		case taken[g.out.Name]:
			p.find(g, Finding{Kind: "name-in-use", Blocking: true, Message: "the console already has a group with this name: rename this one or leave it out"})
		case planned[g.out.Name] > 1:
			p.find(g, Finding{Kind: "name-twice", Blocking: true, Message: "another group in the file has the same name: rename one of them or leave it out"})
		}
	}
}

// PE replaces $name and ${...} in values, and takes \$ for a plain dollar.
var (
	interpolated  = regexp.MustCompile(`(^|[^\\])\$(\{|[A-Za-z_])`)
	escapedDollar = regexp.MustCompile(`\\\$`)
)

// value converts one of PE's values, noting under what name it was changed
// or holds something PE would have filled in.
func (p *planner) value(g *planned, name string, v any) any {
	var fills, escapes bool
	var convert func(v any) any
	convert = func(v any) any {
		switch v := v.(type) {
		case string:
			fills = fills || interpolated.MatchString(v)
			escapes = escapes || escapedDollar.MatchString(v)
			return escapedDollar.ReplaceAllLiteralString(v, "$")
		case []any:
			out := make([]any, len(v))
			for i := range v {
				out[i] = convert(v[i])
			}
			return out
		case map[string]any:
			out := make(map[string]any, len(v))
			for k := range v {
				out[k] = convert(v[k])
			}
			return out
		}
		return v
	}
	out := convert(v)
	if fills {
		p.find(g, Finding{Kind: "interpolation", Subject: name,
			Message: fmt.Sprintf("%s has a $ that Puppet Enterprise replaces with a fact: the console will send the value as written", name)})
	}
	if escapes {
		p.find(g, Finding{Kind: "escaped", Subject: name,
			Message: fmt.Sprintf(`%s has an escaped dollar sign, \$, which becomes a plain $ as Puppet Enterprise would send it`, name)})
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (p *planner) contents(g *planned) {
	pe := g.pe
	g.group.Classes = []classifier.Class{}
	for _, class := range sortedKeys(pe.classes) {
		c := classifier.Class{Name: class, Parameters: map[string]any{}}
		for _, param := range sortedKeys(pe.classes[class]) {
			c.Parameters[param] = p.value(g, class+"::"+param, pe.classes[class][param])
		}
		g.group.Classes = append(g.group.Classes, c)
		g.out.Classes = append(g.out.Classes, class)
	}
	g.group.Parameters = map[string]any{}
	for _, name := range sortedKeys(pe.variables) {
		g.group.Parameters[name] = p.value(g, "$"+name, pe.variables[name])
		g.out.Variables = append(g.out.Variables, name)
	}
	g.group.ConfigData = map[string]any{}
	for _, class := range sortedKeys(pe.configData) {
		for _, param := range sortedKeys(pe.configData[class]) {
			key := class + "::" + param
			g.group.ConfigData[key] = p.value(g, key, pe.configData[class][param])
			g.out.ConfigData = append(g.out.ConfigData, key)
		}
	}
	if err := classifier.ValidateConfigData(g.group.ConfigData); err != nil {
		p.find(g, Finding{Kind: "config-data", Blocking: true, Detail: err.Error(), Message: "its data cannot be imported: " + err.Error()})
	}
	if pe.description != "" {
		p.find(g, Finding{Kind: "description", Message: "its description is left out: the console's groups have none"})
	}
	if len(pe.deleted) > 0 {
		names := strings.Join(pe.deleted, ", ")
		p.find(g, Finding{Kind: "class-deleted", Subject: names, Message: "Puppet Enterprise no longer finds these classes in its code: " + names})
	}
	if len(pe.unknown) > 0 {
		names := strings.Join(pe.unknown, ", ")
		p.find(g, Finding{Kind: "unknown-field", Subject: names, Message: "it has fields the console does not know, which are left out: " + names})
	}
	if g.isRoot {
		p.find(g, Finding{Kind: "root", Message: "it holds what Puppet Enterprise's All Nodes group sets, and applies to every node in the group you import into"})
	}
}

func (p *planner) rules() {
	for _, g := range p.groups {
		if g.isRoot {
			everyone := "."
			g.group.RuleTree = &classifier.Rule{FactPath: "trusted.certname", Operator: "~", Value: &everyone}
			continue
		}
		pins, rule, err := convertRule(g.pe.rule)
		g.group.Pins, g.group.RuleTree, g.noRule = pins, rule, g.pe.rule == nil
		if replacement := p.choices.Groups[g.pe.id].Rule; replacement != nil {
			g.group.RuleTree, g.noRule, g.out.RuleReplaced, err = nil, false, true, nil
			if json.Unmarshal(replacement, &g.group.RuleTree) != nil {
				err = errors.New("the rule given instead is not a match rule")
			}
		}
		if err != nil {
			g.group.RuleTree = nil
			p.find(g, Finding{Kind: "rule", Blocking: true, Detail: err.Error(),
				Message: "its rule cannot be converted exactly: " + err.Error() + ". Give it another rule or leave it out"})
		}
	}
	// Children come after their parent, so going backwards every group's
	// children have their rules by the time it needs them.
	for _, g := range slices.Backward(p.groups) {
		if g.noRule {
			p.ruleFromChildren(g)
		}
		if err := classifier.ValidateRule(g.group.RuleTree); err != nil {
			g.group.RuleTree = nil
			p.find(g, Finding{Kind: "rule", Blocking: true, Detail: err.Error(),
				Message: "its rule cannot be saved: " + err.Error() + ". Give it another rule or leave it out"})
		}
		g.group.RuleTreeSent = true
	}
	for _, g := range p.groups {
		g.out.Pins = append(g.out.Pins, g.group.Pins...)
		g.out.RuleTree = g.group.RuleTree
	}
}

// ruleFromChildren gives g a rule and pins matching exactly the nodes its
// selected children match. PE lets a group without a rule pass what it sets
// to its children's nodes; here a group's nodes are within its parent's.
func (p *planner) ruleFromChildren(g *planned) {
	var rules []classifier.Rule
	seen := map[string]bool{}
	children := 0
	for _, pe := range g.pe.children {
		child := p.byPE[pe]
		if !child.out.Selected {
			continue
		}
		children++
		for _, pin := range child.group.Pins {
			if !seen[pin] {
				seen[pin] = true
				g.group.Pins = append(g.group.Pins, pin)
			}
		}
		if child.group.RuleTree != nil {
			rules = append(rules, *child.group.RuleTree)
		}
	}
	switch {
	case children == 0:
		p.find(g, Finding{Kind: "no-nodes", Message: "it has no rule and no groups beneath it, so it holds no nodes, as in Puppet Enterprise"})
		return
	case len(rules) == 1:
		g.group.RuleTree = &rules[0]
	case len(rules) > 1:
		g.group.RuleTree = &classifier.Rule{Any: rules}
	}
	p.find(g, Finding{Kind: "rule-from-children", Message: "it has no rule of its own: it is given one matching the same nodes as the groups beneath it, which has to be changed when you add a group there"})
}

// environments sets a group's environment only where it says something its
// place in the tree does not already.
func (p *planner) environments(parent classifier.Group, existing []classifier.Group) {
	byID := map[int64]classifier.Group{}
	for _, g := range existing {
		byID[g.ID] = g
	}
	inherited := classifier.DefaultEnvironment
	for g, ok := parent, true; ok; g, ok = byID[*g.ParentID] {
		if g.Environment != nil && *g.Environment != "" {
			inherited = *g.Environment
			break
		}
		if g.ParentID == nil {
			break
		}
	}
	for _, g := range p.groups {
		above := inherited
		if g.above != nil {
			above = g.above.pe.environment
		}
		if g.pe.trumps || g.pe.environment != above || g.pe.environment == classifier.AgentSpecified {
			g.group.Environment = &g.pe.environment
			g.out.Environment = &g.pe.environment
		}
	}
}

// priorities numbers the selected groups above every existing one, parents
// before children, with those whose environment overrides others last and
// so highest.
func (p *planner) priorities(existing []classifier.Group) {
	next := 0
	for _, g := range existing {
		next = max(next, g.Priority)
	}
	for _, trumps := range []bool{false, true} {
		for _, g := range p.groups {
			if !g.out.Selected || g.trumps != trumps {
				continue
			}
			if next >= math.MaxInt32 {
				p.find(g, Finding{Kind: "priority", Blocking: true, Message: "there is no priority left above the console's groups: lower the highest one"})
				continue
			}
			next++
			g.group.Priority, g.out.Priority = next, next
		}
	}
}

func (p *planner) checkClasses(ctx context.Context, existing []classifier.Group, check classifier.ClassChecker) {
	if check == nil {
		return
	}
	all := append(slices.Clone(existing), p.plan.create...)
	for _, g := range p.groups {
		if !g.out.Selected || len(g.group.Classes) == 0 {
			continue
		}
		environment := classifier.EffectiveEnvironment(all, g.group)
		warnings, _ := check(ctx, environment, g.group.Classes)
		for _, w := range warnings {
			subject := w.Class
			if w.Parameter != "" {
				subject += "::" + w.Parameter
			}
			p.find(g, Finding{Kind: "class", Subject: subject, Detail: environment,
				Message: fmt.Sprintf("%s does not match the code deployed in %s", subject, environment)})
		}
	}
}
