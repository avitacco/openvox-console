package classifier

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// Limits on a rule.
const (
	// MaxRuleDepth is how many combinations may sit inside one another.
	MaxRuleDepth = 10
	// MaxRuleConditions is how many conditions a whole rule may hold.
	MaxRuleConditions = 500
)

// Rule is a node of a group's match rule: exactly one of All, Any and Not,
// or a condition. A group without a rule has a nil *Rule.
type Rule struct {
	All []Rule `json:"all,omitempty"`
	Any []Rule `json:"any,omitempty"`
	Not *Rule  `json:"not,omitempty"`

	// A condition names its fact by FactPath, split at dots, or by Path,
	// one element per level, for a name that has dots in it.
	FactPath string   `json:"factPath,omitempty"`
	Path     []string `json:"path,omitempty"`
	Operator string   `json:"operator,omitempty"`
	// Value is nil only for a combination, and in a request that left a
	// condition's value out, which means empty.
	Value *string `json:"value,omitempty"`
}

// RuleError refuses a rule. Part says where, as "rule.all[1].not".
type RuleError struct{ Part, Reason string }

func (e *RuleError) Error() string { return e.Part + ": " + e.Reason }

// ErrRuleBothForms refuses a request whose flat rule and tree differ.
var ErrRuleBothForms = errors.New("send the rule as ruleTree or as rule with ruleMatch, not two different rules")

// ErrRuleNested refuses replacing a nested rule by a request that shows no
// sign of knowing it is one.
var ErrRuleNested = errors.New("this group's rule has nested conditions, which rule and ruleMatch cannot express: update it with ruleTree")

func (r Rule) isCondition() bool {
	return r.FactPath != "" || len(r.Path) > 0 || r.Operator != "" || r.Value != nil
}

// shape names what r is, or says why it is nothing: empty, or several
// things at once.
func (r Rule) shape() (kind, problem string) {
	kinds := []string{}
	if r.All != nil {
		kinds = append(kinds, "all")
	}
	if r.Any != nil {
		kinds = append(kinds, "any")
	}
	if r.Not != nil {
		kinds = append(kinds, "not")
	}
	if r.isCondition() {
		kinds = append(kinds, "condition")
	}
	switch {
	case len(kinds) == 0:
		return "", "is empty: use all, any, not or a condition"
	case len(kinds) > 1:
		return "", "must be only one of all, any, not or a condition"
	case r.All != nil && len(r.All) == 0, r.Any != nil && len(r.Any) == 0:
		return "", "is empty: add a condition or remove it"
	}
	return kinds[0], ""
}

func (r Rule) children() []Rule {
	if r.Not != nil {
		return []Rule{*r.Not}
	}
	return append(append([]Rule{}, r.All...), r.Any...)
}

// wellFormed reports whether every part of r says something. A rule that
// is not must match nothing as a whole: judged part by part, a "not"
// around an empty one would match every node.
func (r Rule) wellFormed() bool {
	if _, problem := r.shape(); problem != "" {
		return false
	}
	for _, c := range r.children() {
		if !c.wellFormed() {
			return false
		}
	}
	return true
}

// ValidateRule checks a rule before it is saved. Nil is no rule.
func ValidateRule(r *Rule) error {
	if r == nil {
		return nil
	}
	conditions := 0
	return r.validate("rule", 0, &conditions)
}

func (r Rule) validate(part string, depth int, conditions *int) error {
	refuse := func(format string, a ...any) error {
		return &RuleError{Part: part, Reason: fmt.Sprintf(format, a...)}
	}
	kind, problem := r.shape()
	if problem != "" {
		return refuse("%s", problem)
	}
	if kind != "condition" {
		if depth == MaxRuleDepth {
			return refuse("a rule may be nested at most %d levels deep", MaxRuleDepth)
		}
		if kind == "not" {
			return r.Not.validate(part+".not", depth+1, conditions)
		}
		for i, c := range r.children() {
			if err := c.validate(fmt.Sprintf("%s.%s[%d]", part, kind, i), depth+1, conditions); err != nil {
				return err
			}
		}
		return nil
	}

	if *conditions++; *conditions > MaxRuleConditions {
		return refuse("a rule may have at most %d conditions", MaxRuleConditions)
	}
	switch {
	case r.FactPath != "" && len(r.Path) > 0:
		return refuse("give factPath or path, not both")
	case len(r.Path) == 0 && strings.TrimSpace(r.FactPath) == "":
		return refuse("a fact path is required")
	}
	for _, segment := range r.Path {
		if segment == "" {
			return refuse("a path may not have an empty part")
		}
	}
	switch r.Operator {
	case "=", "!=", ">", "<", ">=", "<=":
	case "~":
		if _, err := regexp.Compile(r.value()); err != nil {
			return refuse("the value is not a valid regular expression: %s", err)
		}
	default:
		return refuse("unknown operator %q: use = != ~ > < >= or <=", r.Operator)
	}
	return nil
}

func (r Rule) value() string {
	if r.Value == nil {
		return ""
	}
	return *r.Value
}

func (r Rule) segments() []string {
	if len(r.Path) > 0 {
		return r.Path
	}
	return strings.Split(r.FactPath, ".")
}

// matches evaluates a well-formed rule.
func (r Rule) matches(certname string, facts map[string]any) bool {
	switch {
	case r.Not != nil:
		return !r.Not.matches(certname, facts)
	case r.All != nil:
		for _, c := range r.All {
			if !c.matches(certname, facts) {
				return false
			}
		}
		return true
	case r.Any != nil:
		for _, c := range r.Any {
			if c.matches(certname, facts) {
				return true
			}
		}
		return false
	}
	value, ok := lookupFact(certname, facts, r.segments())
	return compare(value, ok, r.Operator, r.value())
}

// FlatRule is the tree a flat rule stands for, nil when it has no
// conditions.
func FlatRule(conditions []Condition, mode string) *Rule {
	if len(conditions) == 0 {
		return nil
	}
	parts := make([]Rule, len(conditions))
	for i, c := range conditions {
		value := c.Value
		parts[i] = Rule{FactPath: c.FactPath, Operator: c.Operator, Value: &value}
	}
	if mode == RuleMatchAny {
		return &Rule{Any: parts}
	}
	return &Rule{All: parts}
}

// Flat is r as a flat rule and its mode. False when it cannot be one: it
// nests, negates, or names a fact by list.
func (r *Rule) Flat() ([]Condition, string, bool) {
	if r == nil {
		return []Condition{}, RuleMatchAll, true
	}
	parts, mode := r.All, RuleMatchAll
	switch {
	case r.Not != nil:
		return nil, "", false
	case r.Any != nil:
		parts, mode = r.Any, RuleMatchAny
	case r.isCondition():
		parts = []Rule{*r}
	}
	flat := make([]Condition, len(parts))
	for i, p := range parts {
		// An empty fact path is flat: older versions accepted one.
		if len(p.Path) > 0 || !p.isCondition() || p.All != nil || p.Any != nil || p.Not != nil {
			return nil, "", false
		}
		flat[i] = Condition{FactPath: p.FactPath, Operator: p.Operator, Value: p.value()}
	}
	return flat, mode, true
}

// effectiveRule is the rule g is matched by, whichever form it was given
// in, and nil when it has none or the one it has is not well formed.
func (g Group) effectiveRule() *Rule {
	r := g.RuleTree
	if r == nil {
		r = FlatRule(g.Rule, g.RuleMatch)
	}
	if r == nil || !r.wellFormed() {
		return nil
	}
	return r
}

// requestedRule settles the rule a create or update asks for, given the
// one stored (nil for a create or when there is none).
//
// A client that sends back what it read, with its change made to one of
// the forms, sends both and they differ. The one that is no longer what is
// stored is the one it changed.
func (g Group) requestedRule(stored *Rule) (*Rule, error) {
	mode, err := normaliseRuleMatch(g.RuleMatch)
	if err != nil {
		return nil, err
	}
	asFlat := FlatRule(g.Rule, mode)
	storedFlat, storedMode, storedIsFlat := stored.Flat()
	rule := g.RuleTree
	switch {
	case g.RuleTree == nil && !g.RuleTreeSent:
		// A client that knows only flat rules was never shown a nested
		// one, so what it sends cannot mean to replace it.
		if !storedIsFlat {
			return nil, ErrRuleNested
		}
		rule = asFlat
	case g.Rule == nil || sameRule(asFlat, g.RuleTree):
	case sameRule(asFlat, FlatRule(storedFlat, storedMode)) && storedIsFlat:
	case sameRule(g.RuleTree, stored) && storedIsFlat:
		rule = asFlat
	default:
		return nil, ErrRuleBothForms
	}
	return rule, ValidateRule(rule)
}

// sameRule compares two rules as they are written, except that a flat
// rule is the same in either form.
func sameRule(a, b *Rule) bool {
	flatA, modeA, okA := a.Flat()
	flatB, modeB, okB := b.Flat()
	if okA && okB {
		return modeA == modeB && reflect.DeepEqual(flatA, flatB)
	}
	return reflect.DeepEqual(a, b)
}

// setRule records r on g in every form it can be read in.
func (g *Group) setRule(r *Rule) {
	g.RuleTree = r
	g.Rule, g.RuleMatch, _ = r.Flat()
}

// RuleFacts names every fact the rules of groups look at, by its first
// level ("os" for os.family). With only these, and the names of all the
// nodes, every group matches the nodes it would with all of their facts.
func RuleFacts(groups []Group) []string {
	seen := map[string]bool{}
	var visit func(r Rule)
	visit = func(r Rule) {
		if r.isCondition() {
			seen[r.segments()[0]] = true
		}
		for _, c := range r.children() {
			visit(c)
		}
	}
	for _, g := range groups {
		if rule := g.effectiveRule(); rule != nil {
			visit(*rule)
		}
	}
	return slices.Sorted(maps.Keys(seen))
}
