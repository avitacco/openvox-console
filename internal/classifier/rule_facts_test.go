package classifier

import (
	"reflect"
	"testing"
)

func TestRuleFacts(t *testing.T) {
	v := "x"
	groups := []Group{
		{ID: 1, IsRoot: true},
		{ID: 2, Rule: []Condition{{FactPath: "os.family", Operator: "=", Value: "x"}, {FactPath: "role", Operator: "=", Value: "x"}}},
		{ID: 3, RuleTree: &Rule{Any: []Rule{
			{Not: &Rule{All: []Rule{{Path: []string{"my.dotted", "a"}, Operator: "=", Value: &v}}}},
			{FactPath: "trusted.extensions.pp_role", Operator: "=", Value: &v},
			{FactPath: "os.release.major", Operator: "=", Value: &v},
		}}},
		{ID: 4, Pins: []string{"n1"}},
	}
	if got := RuleFacts(groups); !reflect.DeepEqual(got, []string{"my.dotted", "os", "role", "trusted"}) {
		t.Errorf("RuleFacts = %v", got)
	}
}
