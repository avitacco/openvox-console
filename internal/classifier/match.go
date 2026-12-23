package classifier

import (
	"fmt"
	"regexp"
	"strconv"
)

// ownMatch reports whether g, judged on its own and ignoring its
// ancestors, applies to a node named certname with the given facts (a
// decoded JSON object: fact name -> value, where a structured fact's
// value is itself a nested map).
//
// The root matches every node. Any other group matches a node that is
// explicitly pinned to it, or that satisfies its rule. A group with
// neither pins nor a rule matches no node - an empty rule is not treated
// as "match everyone," since that would make an accidentally-incomplete
// group dangerous by default.
//
// Unexported on purpose: whether a group really applies depends on its
// ancestors too, which only Tree knows. A caller holding one group
// cannot get the right answer, so there is no exported way to ask.
func ownMatch(g Group, certname string, facts map[string]any) bool {
	if g.IsRoot {
		return true
	}
	for _, pinned := range g.Pins {
		if pinned == certname {
			return true
		}
	}

	rule := g.effectiveRule()
	return rule != nil && rule.matches(certname, facts)
}

// compare judges a fact's value, or its absence (!ok): a missing fact
// satisfies "!=" only.
func compare(value any, ok bool, operator, want string) bool {
	switch operator {
	case "=":
		return ok && factEquals(value, want)
	case "!=":
		return !ok || !factEquals(value, want)
	case "~":
		if !ok {
			return false
		}
		re, err := regexp.Compile(want)
		if err != nil {
			return false
		}
		return re.MatchString(fmt.Sprint(value))
	case ">", "<", ">=", "<=":
		return ok && factCompare(value, want, operator)
	default:
		return false
	}
}

// lookupFact follows path through nested fact maps.
//
// trusted.certname is the certname being judged, whatever the facts say:
// it is known without any, and cannot be claimed by a node.
func lookupFact(certname string, facts map[string]any, path []string) (any, bool) {
	if len(path) == 2 && path[0] == "trusted" && path[1] == "certname" {
		return certname, true
	}
	var cur any = facts
	for _, part := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

func factEquals(factValue any, ruleValue string) bool {
	return fmt.Sprint(factValue) == ruleValue
}

func factCompare(factValue any, ruleValue, op string) bool {
	a, aOK := toFloat(factValue)
	b, err := strconv.ParseFloat(ruleValue, 64)
	if !aOK || err != nil {
		return false
	}
	switch op {
	case ">":
		return a > b
	case "<":
		return a < b
	case ">=":
		return a >= b
	case "<=":
		return a <= b
	}
	return false
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(n, 64)
		return f, err == nil
	default:
		return 0, false
	}
}
