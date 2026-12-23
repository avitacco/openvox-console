package classifier

import (
	"encoding/json"
	"errors"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func parseRule(t *testing.T, text string) *Rule {
	t.Helper()
	var r *Rule
	if err := json.Unmarshal([]byte(text), &r); err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return r
}

const redHatWebOrProxy = `{"all":[{"factPath":"os.family","operator":"=","value":"RedHat"},
	{"any":[{"factPath":"role","operator":"=","value":"web"},{"factPath":"role","operator":"=","value":"proxy"}]}]}`

func TestRule_Nested(t *testing.T) {
	node := func(family, role, dc string) map[string]any {
		f := map[string]any{"os": map[string]any{"family": family}}
		if role != "" {
			f["role"] = role
		}
		if dc != "" {
			f["datacenter"] = dc
		}
		return f
	}
	extension := map[string]any{"trusted": map[string]any{"certname": "forged.example.com",
		"extensions": map[string]any{"pp_role": "web", "1.3.6.1.4.1.34380.1.2.77": "rack-7"}}}
	notEast := `{"all":[{"factPath":"os.family","operator":"=","value":"RedHat"},{"not":{"factPath":"datacenter","operator":"=","value":"east"}}]}`
	for name, tt := range map[string]struct {
		rule  string
		facts map[string]any
		want  bool
	}{
		"inner any holds":              {redHatWebOrProxy, node("RedHat", "proxy", ""), true},
		"inner any fails":              {redHatWebOrProxy, node("RedHat", "db", ""), false},
		"outer all fails":              {redHatWebOrProxy, node("Debian", "web", ""), false},
		"not, elsewhere":               {notEast, node("RedHat", "", "west"), true},
		"not, fact missing":            {notEast, node("RedHat", "", ""), true},
		"not, there":                   {notEast, node("RedHat", "", "east"), false},
		"not of not":                   {`{"not":{"not":{"factPath":"role","operator":"=","value":"web"}}}`, node("", "web", ""), true},
		"not of missing comparison":    {`{"not":{"factPath":"role","operator":">","value":"1"}}`, node("", "", ""), true},
		"certname without facts":       {`{"factPath":"trusted.certname","operator":"~","value":"^web"}`, nil, true},
		"certname is never the fact's": {`{"path":["trusted","certname"],"operator":"~","value":"^forged"}`, extension, false},
		"extension by short name":      {`{"factPath":"trusted.extensions.pp_role","operator":"=","value":"web"}`, extension, true},
		"extension by OID":             {`{"path":["trusted","extensions","1.3.6.1.4.1.34380.1.2.77"],"operator":"=","value":"rack-7"}`, extension, true},
		"OID as a dotted path":         {`{"factPath":"trusted.extensions.1.3.6.1.4.1.34380.1.2.77","operator":"=","value":"rack-7"}`, extension, false},
		"empty not matches nobody":     {`{"not":{"all":[]}}`, nil, false},
		"malformed under not":          {`{"not":{"all":[{"factPath":"role","operator":"=","value":"x"},{}]}}`, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := ownMatch(Group{RuleTree: parseRule(t, tt.rule)}, "web1.example.com", tt.facts); got != tt.want {
				t.Errorf("match = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateRule(t *testing.T) {
	cond := `{"factPath":"a","operator":"=","value":"1"}`
	nest := func(levels int) string {
		return strings.Repeat(`{"not":`, levels) + cond + strings.Repeat("}", levels)
	}
	many := func(n int) string { return `{"any":[` + strings.TrimSuffix(strings.Repeat(cond+",", n), ",") + `]}` }
	for text, want := range map[string]string{
		`null`:           "",
		cond:             "",
		redHatWebOrProxy: "",
		nest(10):         "",
		many(500):        "",
		`{"path":["trusted","extensions","1.2.3"],"operator":"!=","value":""}`: "",
		`{}`:         "rule: is empty",
		`{"all":[]}`: "rule: is empty",
		`{"all":[` + cond + `,{"not":{"any":[]}}]}`:                "rule.all[1].not: is empty",
		`{"al":[` + cond + `]}`:                                    "rule: is empty",
		`{"all":[` + cond + `],"not":` + cond + `}`:                "only one of",
		`{"not":` + cond + `,"factPath":"a"}`:                      "only one of",
		nest(11):                                                   "10 levels",
		many(501):                                                  "500 conditions",
		`{"factPath":" ","operator":"=","value":"1"}`:              "fact path is required",
		`{"operator":"!=","value":"1"}`:                            "fact path is required",
		`{"factPath":"a","path":["a"],"operator":"=","value":"1"}`: "not both",
		`{"path":["a",""],"operator":"=","value":"1"}`:             "empty part",
		`{"factPath":"a","operator":"like","value":"1"}`:           "unknown operator",
		`{"any":[{"factPath":"a","operator":"~","value":"("}]}`:    "rule.any[0]: the value is not a valid regular expression",
	} {
		err := ValidateRule(parseRule(t, text))
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%.90s: error = %v, want %q", text, err, want)
		}
	}
}

func TestRequestedRule(t *testing.T) {
	flat := func(v string) []Condition { return []Condition{{FactPath: "role", Operator: "=", Value: v}} }
	nested := parseRule(t, redHatWebOrProxy)
	stored := FlatRule(flat("web"), "all")
	for name, tt := range map[string]struct {
		stored *Rule
		group  Group
		want   *Rule
		err    error
	}{
		"flat over flat":                  {stored, Group{Rule: flat("db"), RuleMatch: "any"}, FlatRule(flat("db"), "any"), nil},
		"neither form clears a flat rule": {stored, Group{}, nil, nil},
		"flat over nested":                {nested, Group{Rule: flat("db")}, nil, ErrRuleNested},
		"neither form over nested":        {nested, Group{}, nil, ErrRuleNested},
		"tree over nested":                {nested, Group{RuleTree: stored}, stored, nil},
		"null tree clears nested":         {nested, Group{RuleTreeSent: true}, nil, nil},
		"both, the same":                  {nil, Group{RuleTree: stored, Rule: flat("web")}, stored, nil},
		"both, flat changed":              {stored, Group{RuleTree: stored, RuleTreeSent: true, Rule: flat("db")}, FlatRule(flat("db"), "all"), nil},
		"both, first flat rule added":     {nil, Group{RuleTreeSent: true, Rule: flat("db")}, FlatRule(flat("db"), "all"), nil},
		"both, tree changed":              {stored, Group{RuleTree: nested, Rule: flat("web")}, nested, nil},
		"both, changed apart":             {stored, Group{RuleTree: nested, Rule: flat("db")}, nil, ErrRuleBothForms},
		"flat beside a nested echo":       {nested, Group{RuleTree: nested, Rule: flat("db")}, nil, ErrRuleBothForms},
		"unknown mode":                    {nil, Group{Rule: flat("db"), RuleMatch: "some"}, nil, ErrInvalidRuleMatch},
	} {
		got, err := tt.group.requestedRule(tt.stored)
		if !errors.Is(err, tt.err) || !sameRule(got, tt.want) {
			t.Errorf("%s: %+v, %v; want %+v, %v", name, got, err, tt.want, tt.err)
		}
	}
}

// oldFlatMatch is how a flat rule was judged before rules could nest. It
// is kept here so that what an existing rule matches cannot drift: rules
// decide who may act on a node as well as its classes.
func oldFlatMatch(rule []Condition, mode string, facts map[string]any) bool {
	lookup := func(path string) (any, bool) {
		var cur any = facts
		for _, part := range strings.Split(path, ".") {
			m, ok := cur.(map[string]any)
			if !ok {
				return nil, false
			}
			if cur, ok = m[part]; !ok {
				return nil, false
			}
		}
		return cur, true
	}
	if len(rule) == 0 {
		return false
	}
	for _, c := range rule {
		v, ok := lookup(c.FactPath)
		if held := compare(v, ok, c.Operator, c.Value); held == (mode == RuleMatchAny) {
			return held
		}
	}
	return mode != RuleMatchAny
}

func TestFlatRule_MatchesAsBefore(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	pick := func(from ...string) string { return from[rng.Intn(len(from))] }
	value := func() any {
		return []any{"web", "db", "", "10", float64(10), float64(9), true, nil, []any{"web"}, map[string]any{"b": "web"}}[rng.Intn(10)]
	}
	matched := 0
	const rounds = 50000
	for range rounds {
		rule := make([]Condition, rng.Intn(4))
		for i := range rule {
			rule[i] = Condition{FactPath: pick("a", "b", "a.b", "a.b.c", "", ".", "missing"),
				Operator: pick("=", "!=", "~", ">", "<", ">=", "<=", "bogus"), Value: pick("web", "10", "", "^w", "(", "true", "9.5")}
		}
		mode := pick(RuleMatchAll, RuleMatchAny)
		facts := map[string]any{}
		for _, k := range []string{"a", "b"} {
			if rng.Intn(3) > 0 {
				facts[k] = value()
			}
		}
		want := oldFlatMatch(rule, mode, facts)
		if want {
			matched++
		}
		// As a request gives it, and as the store reads it back.
		raw, _ := json.Marshal(FlatRule(rule, mode))
		for form, g := range map[string]Group{"flat": {Rule: rule, RuleMatch: mode}, "stored": {RuleTree: parseRule(t, string(raw))}} {
			if got := ownMatch(g, "n", facts); got != want {
				t.Fatalf("%s %s %v on %v = %v, was %v", form, mode, rule, facts, got, want)
			}
		}
	}
	if matched < rounds/10 || matched > rounds*9/10 {
		t.Errorf("only %d of %d matched: the comparison says little", matched, rounds)
	}
}

// Rules older versions accepted still read as they were written.
func TestRule_FlatOfAnEmptyFactPath(t *testing.T) {
	want := []Condition{{Operator: "=", Value: "x"}, {FactPath: "kernel", Operator: "=", Value: "Linux"}}
	got, mode, ok := FlatRule(want, RuleMatchAny).Flat()
	if !ok || mode != RuleMatchAny || !reflect.DeepEqual(got, want) {
		t.Errorf("Flat() = %v %q %v", got, mode, ok)
	}
}
