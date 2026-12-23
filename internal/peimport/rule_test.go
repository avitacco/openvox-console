package peimport

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/classifier"
)

// peMatches evaluates a PE rule as its documentation describes, written
// apart from the converter so that one checks the other.
func peMatches(rule any, name string, facts map[string]any) bool {
	parts := rule.([]any)
	switch parts[0] {
	case "and":
		for _, p := range parts[1:] {
			if !peMatches(p, name, facts) {
				return false
			}
		}
		return true
	case "or":
		for _, p := range parts[1:] {
			if peMatches(p, name, facts) {
				return true
			}
		}
		return false
	case "not":
		return !peMatches(parts[1], name, facts)
	}
	var value any
	if parts[1] == "name" {
		value = name
	} else {
		path := parts[1].([]any)
		if path[0] == "fact" {
			value = facts
		} else {
			value = facts["trusted"]
		}
		for _, step := range path[1:] {
			m, _ := value.(map[string]any)
			value = m[step.(string)]
		}
	}
	if value == nil {
		return false
	}
	text, want := fmt.Sprint(value), fmt.Sprint(parts[2])
	if parts[0] == "=" {
		return text == want
	}
	if parts[0] == "~" {
		return regexp.MustCompile(want).MatchString(text)
	}
	a, errA := strconv.ParseFloat(text, 64)
	b, errB := strconv.ParseFloat(want, 64)
	if errA != nil || errB != nil {
		return false
	}
	return map[any]bool{">": a > b, ">=": a >= b, "<": a < b, "<=": a <= b}[parts[0]]
}

func consoleMatches(pins []string, rule *classifier.Rule, name string, facts map[string]any) bool {
	return classifier.NewTree([]classifier.Group{{ID: 1, IsRoot: true}, {ID: 2, Pins: pins, RuleTree: rule}}).Contains(2, name, facts)
}

func randomNode(r *rand.Rand) (string, map[string]any) {
	pick := func(options ...any) any { return options[r.IntN(len(options))] }
	name := pick("web1", "db1", "www.a").(string)
	facts := map[string]any{
		"os":      map[string]any{"family": pick("RedHat", "Debian"), "release": map[string]any{"major": pick("8", "9", "10", "rolling")}},
		"virtual": pick(true, false), "ram": pick(512.0, 2048.0, "1024"),
		"trusted": map[string]any{"certname": name, "extensions": map[string]any{"1.2.3": pick("gold", "tin")}},
	}
	if r.IntN(3) == 0 {
		delete(facts, "ram")
	}
	return name, facts
}

func randomRule(r *rand.Rand, depth int) any {
	if depth > 0 && r.IntN(2) == 0 {
		if r.IntN(3) == 0 {
			return []any{"not", randomRule(r, depth-1)}
		}
		rule := []any{[]any{"and", "or"}[r.IntN(2)]}
		for range 1 + r.IntN(3) {
			rule = append(rule, randomRule(r, depth-1))
		}
		return rule
	}
	leaves := []any{
		[]any{"=", "name", "db1"}, []any{"=", "name", "web1"}, []any{"~", "name", "^w"},
		[]any{"=", []any{"trusted", "certname"}, "web1"}, []any{"=", []any{"trusted", "extensions", "1.2.3"}, "gold"},
		[]any{"=", []any{"fact", "os", "family"}, "RedHat"}, []any{">=", []any{"fact", "os", "release", "major"}, "9"},
		[]any{"<", []any{"fact", "ram"}, json.Number("1024")}, []any{"=", []any{"fact", "virtual"}, "true"},
		[]any{"=", []any{"fact", "virtual"}, false}, []any{"~", []any{"fact", "missing"}, "."}, []any{">", []any{"fact", "ram"}, "x"},
	}
	return leaves[r.IntN(len(leaves))]
}

func TestConvertRule_MatchesTheSameNodes(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	matched := 0
	const rules, nodes = 20000, 5
	for range rules {
		rule := randomRule(r, 4)
		pins, converted, err := convertRule(rule)
		if err != nil {
			t.Fatalf("%v: %v", rule, err)
		}
		if err := classifier.ValidateRule(converted); err != nil {
			t.Fatalf("%v converts to a rule that cannot be saved: %v", rule, err)
		}
		for range nodes {
			name, facts := randomNode(r)
			want := peMatches(rule, name, facts)
			if got := consoleMatches(pins, converted, name, facts); got != want {
				t.Fatalf("%v on %s %v = %v, PE says %v", rule, name, facts, got, want)
			}
			if want {
				matched++
			}
		}
	}
	if matched < rules || matched > rules*(nodes-1) {
		t.Errorf("only %d of %d matched: the comparison says little", matched, rules*nodes)
	}
}

func ruleFrom(t *testing.T, text string) any {
	t.Helper()
	var rule any
	if err := decode([]byte(text), &rule); err != nil {
		t.Fatal(err)
	}
	return rule
}

func TestConvertRule_Shape(t *testing.T) {
	for in, want := range map[string]string{
		`null`:             `[] null`,
		`["=","name","a"]`: `[a] null`,
		`["or",["=","name","a"],["=","name","b"],["=","name","a"]]`:             `[a b] null`,
		`["or",["and",["=",["fact","os","family"],"RedHat"]],["=","name","a"]]`: `[a] {"all":[{"factPath":"os.family","operator":"=","value":"RedHat"}]}`,
		`["and",["=","name","a"]]`:                                              `[] {"all":[{"factPath":"trusted.certname","operator":"=","value":"a"}]}`,
		`["=",["trusted","extensions","1.2"],3]`:                                `[] {"path":["trusted","extensions","1.2"],"operator":"=","value":"3"}`,
	} {
		pins, rule, err := convertRule(ruleFrom(t, in))
		text, _ := json.Marshal(rule)
		if got := fmt.Sprint(pins, " ", string(text)); err != nil || got != want {
			t.Errorf("%s = %s %v, want %s", in, got, err, want)
		}
	}
}

func TestConvertRule_Refuses(t *testing.T) {
	for in, want := range map[string]string{
		`["<:",["fact","a"],"1"]`:                   "array contains",
		`["and",["not",["<:",["fact","a"],"1"]]]`:   "array contains",
		`["=",["fact","a",0,"b"],"1"]`:              "item 0 of the array a",
		`["~",["fact","a"],"^(?!lab)"]`:             `"^(?!lab)" uses something the console does not support`,
		`["~",["fact","a"],"(a)\\1"]`:               "does not support",
		`["~",["fact","a"],"[a-z&&[^b]]"]`:          "combines character classes",
		`["~",["fact","a"],"[a[bc]]"]`:              "combines character classes",
		`["~",["fact","a"],"[[:alpha:]]"]`:          "combines character classes",
		`["~",["fact","a"],"[]a]"]`:                 "starting with ]",
		`["~",["fact","a"],"(?iU)a"]`:               "flag U",
		`["~",["fact","a"],"a\\vb"]`:                `uses \v`,
		`["=","nodename","a"]`:                      `property "nodename"`,
		`["=",["fact","trusted","certname"],"a"]`:   `fact named "trusted"`,
		`["=",["fact",""],"a"]`:                     "empty part",
		`["=",["fact","a"],null]`:                   "not text or a number",
		`["=",["fact","a"]]`:                        "not a fact, an operator and a value",
		`["and"]`:                                   "without conditions",
		`["not",["=","name","a"],["=","name","b"]]`: "exactly one condition",
		`["xor",["=","name","a"]]`:                  "operator the console does not know",
		`{"and":[]}`:                                "not a condition",
	} {
		if _, rule, err := convertRule(ruleFrom(t, in)); err == nil || rule != nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %v, want an error with %q", in, err, want)
		}
	}
	// What can be read of it is still given.
	if pins, _, err := convertRule(ruleFrom(t, `["or",["<:",["fact","a"],"1"],["=","name","n"]]`)); err == nil || len(pins) != 1 {
		t.Errorf("pins beside a rule that cannot be converted = %v, %v", pins, err)
	}
	for _, fine := range []string{`^web\d+\.(eu|us)$`, `[\[\]a]`, `\Q[a&&b]\E`, `(?i)abc`, `a&&b`, `\[[^x]+`, `(?i:U)`} {
		if err := checkPattern(fine); err != nil {
			t.Errorf("%s: %v", fine, err)
		}
	}
}
