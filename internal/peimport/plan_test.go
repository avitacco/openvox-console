package peimport

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/classifier"
	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
)

func consoleGroups() []classifier.Group {
	return []classifier.Group{
		{ID: 1, Name: "All Nodes", IsRoot: true},
		{ID: 7, Name: "Ours", Priority: 40, ParentID: new(int64(1)), Pins: []string{"db1.example.com"},
			Classes: []classifier.Class{{Name: "base", Parameters: map[string]any{}}}, Parameters: map[string]any{"tier": "ours"}},
	}
}

func testFleet() []openvoxdb.NodeAllFacts {
	node := func(name, role string) openvoxdb.NodeAllFacts {
		return openvoxdb.NodeAllFacts{Certname: name, Facts: map[string]any{"role": role, "os": map[string]any{"family": "RedHat"}}}
	}
	return []openvoxdb.NodeAllFacts{node("db1.example.com", "none"), node("db2.example.com", "postgres"), node("idle.example.com", "none")}
}

const (
	masterID    = "00000002-0000-4000-9000-000000000000"
	infraID     = "00000001-0000-4000-9000-000000000000"
	databasesID = "00000014-0000-4000-9000-000000000000"
	webID       = "0000000b-0000-4000-9000-000000000000"
)

func planOf(t *testing.T, data []byte, choices Choices, check classifier.ClassChecker) *Plan {
	t.Helper()
	e := parsed(t, data)
	plan, err := makePlan(context.Background(), e, choices, consoleGroups(), check)
	if err != nil {
		t.Fatal(err)
	}
	plan.compare(e, consoleGroups(), testFleet())
	return plan
}

func unmarshalChoices(t *testing.T, text string) Choices {
	t.Helper()
	var c Choices
	if err := json.Unmarshal([]byte(text), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func (plan *Plan) group(name string) *PlannedGroup {
	for i := range plan.Groups {
		if plan.Groups[i].Name == name {
			return &plan.Groups[i]
		}
	}
	return &PlannedGroup{}
}

func (plan *Plan) created(name string) classifier.Group {
	i := slices.IndexFunc(plan.create, func(g classifier.Group) bool { return g.Name == name })
	if i < 0 {
		return classifier.Group{}
	}
	return plan.create[i]
}

func (plan *Plan) kinds(group string) string {
	var kinds []string
	for _, f := range plan.Findings {
		if f.Group == group {
			kinds = append(kinds, f.Kind)
		}
	}
	slices.Sort(kinds)
	return strings.Join(kinds, " ")
}

// acceptable checks what the store would refuse.
func acceptable(t *testing.T, plan *Plan) {
	t.Helper()
	names, priorities, ids := map[string]bool{"All Nodes": true, "Ours": true}, map[int]bool{40: true}, map[int64]bool{1: true, 7: true}
	for _, g := range plan.create {
		if names[g.Name] || priorities[g.Priority] || g.Name == "" || !ids[*g.ParentID] {
			t.Errorf("%q: its name or priority %d is taken, or its parent does not come first", g.Name, g.Priority)
		}
		names[g.Name], priorities[g.Priority], ids[g.ID] = true, true, true
		if err := classifier.ValidateRule(g.RuleTree); err != nil {
			t.Errorf("%q: %v", g.Name, err)
		}
		if err := classifier.ValidateConfigData(g.ConfigData); err != nil {
			t.Errorf("%q: %v", g.Name, err)
		}
	}
}

func TestPlan_Export(t *testing.T) {
	plan := planOf(t, fixture(t, "export.json"), Choices{}, nil)
	if plan.blocked || len(plan.create) != 10 {
		t.Fatalf("blocked %v, %d groups: %+v", plan.blocked, len(plan.create), plan.Findings)
	}
	acceptable(t, plan)

	for name, left := range map[string]string{"PE Infrastructure": "infrastructure", "PE Master": "infrastructure", "Webservers": ""} {
		if g := plan.group(name); g.LeftOut != left || g.Selected != (left == "") {
			t.Errorf("%s: selected %v, left out as %q", name, g.Selected, g.LeftOut)
		}
	}
	// Contents.
	web := plan.created("Webservers")
	if text, _ := json.Marshal([]any{web.Classes, web.Parameters, web.ConfigData}); string(text) !=
		`[[{"name":"apache","parameters":{"keepalive_timeout":"5","serveradmin":"bofh@example.com"}}],{"ntp_servers":["0.us.pool.ntp.org","1.us.pool.ntp.org"]},{"nginx::port":8080}]` {
		t.Errorf("Webservers holds %s", text)
	}
	proxies := plan.created("Web and proxies")
	if got := proxies.Classes[0].Parameters["password"]; got != "$1$hunter2secret" {
		t.Errorf("an escaped password becomes %v", got)
	}
	if strings.Join(proxies.Pins, " ") != "db1.example.com spare.example.com" || proxies.RuleTree == nil || len(proxies.RuleTree.All) != 3 {
		t.Errorf("Web and proxies: pins %v, rule %+v", proxies.Pins, proxies.RuleTree)
	}
	if got := plan.kinds("Web and proxies"); got != "escaped interpolation" {
		t.Errorf("findings of Web and proxies: %s", got)
	}

	// Environments, only where they say something.
	for name, want := range map[string]string{
		"All Environments": "", "Production environment": "production", "Development environment": "development",
		"Development one-time run exception": "agent-specified", "Webservers": "", "Databases": "", "MySQL": "staging",
	} {
		got := ""
		if e := plan.created(name).Environment; e != nil {
			got = *e
		}
		if got != want {
			t.Errorf("%s sets environment %q, want %q", name, got, want)
		}
	}
	// The environment groups that override others rank above everything.
	lowest := plan.created("Production environment").Priority
	for _, g := range plan.create {
		env := strings.Contains(g.Name, "evelopment") || g.Name == "Production environment"
		if g.Priority <= 40 || (!env && g.Priority > min(lowest, plan.created("Development environment").Priority)) {
			t.Errorf("%s has priority %d", g.Name, g.Priority)
		}
	}

	// A disagreement, and what changes for whom.
	i := slices.IndexFunc(plan.Findings, func(f Finding) bool { return f.Kind == "conflict" && f.Subject == "ntp::servers" })
	if i < 0 || plan.Findings[i].Group != "Time" || strings.Join(plan.Findings[i].Others, " ") != "Postgres" || plan.Findings[i].Count != 1 {
		t.Errorf("the conflict over ntp::servers: %+v", plan.Findings)
	}
	if plan.Effect.KnownNodes != 3 || len(plan.Effect.Changed) != 3 {
		t.Fatalf("effect: %+v", plan.Effect)
	}
	if c := plan.Effect.Changed[0]; c.Certname != "db1.example.com" || strings.Join(c.AddedClasses, " ") != "ntp profile::db profile::web" || strings.Join(c.Changed, " ") != "$tier" {
		t.Errorf("db1 changes by %+v", c)
	}
}

// A group without a rule holds what the groups beneath it hold, and its
// classes reach their nodes and no others.
func TestPlan_GroupWithoutRule(t *testing.T) {
	plan := planOf(t, fixture(t, "export.json"), Choices{}, nil)
	if got := plan.group("Databases").Nodes; got != 2 || plan.kinds("Databases") != "rule-from-children" {
		t.Errorf("Databases has %d nodes, findings %s", got, plan.kinds("Databases"))
	}
	tree := classifier.NewTree(append(consoleGroups(), plan.create...))
	for _, node := range testFleet() {
		_, got := tree.Classify(node.Certname, node.Facts).Classes["profile::db"]
		if want := node.Certname != "idle.example.com"; got != want {
			t.Errorf("%s gets the class of the group above: %v, want %v", node.Certname, got, want)
		}
	}
}

func TestPlan_Choices(t *testing.T) {
	yes, no := true, false
	export := fixture(t, "export.json")

	plan := planOf(t, export, Choices{ParentID: new(int64(7)), Groups: map[string]Choice{
		databasesID: {Include: &no},
		infraID:     {Include: &yes},
		masterID:    {Include: &yes, Name: "Old primary"},
		webID:       {Rule: json.RawMessage(`{"not":{"factPath":"role","operator":"=","value":"x"}}`)},
	}}, nil)
	if plan.blocked {
		t.Fatalf("blocked: %+v", plan.Findings)
	}
	acceptable(t, plan)
	if plan.group("Postgres").LeftOut != "parent" || plan.group("Databases").LeftOut != "choice" {
		t.Errorf("leaving a group out: %+v", plan.group("Postgres"))
	}
	if g := plan.created("Old primary"); g.Name == "" || *g.ParentID != plan.created("PE Infrastructure").ID {
		t.Errorf("the renamed group: %+v", g)
	}
	if g := planOf(t, export, unmarshalChoices(t, `{"groups":{"`+webID+`":{"rule":null}}}`), nil).group("Web and proxies"); !g.RuleReplaced || g.RuleTree != nil {
		t.Errorf("a rule replaced by none: %+v", g)
	}
	if *plan.created("Webservers").ParentID != 7 {
		t.Error("a top group is not beneath the chosen parent")
	}
	if g := plan.created("Web and proxies"); g.RuleTree == nil || g.RuleTree.Not == nil || len(g.Pins) != 2 {
		t.Errorf("the replaced rule: %+v %v", g.RuleTree, g.Pins)
	}

	for name, choices := range map[string]Choices{
		"an unknown parent": {ParentID: new(int64(99))}, "an unknown group": {Groups: map[string]Choice{"nope": {}}},
	} {
		if _, err := makePlan(t.Context(), parsed(t, export), choices, consoleGroups(), nil); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// Every blocking finding, and that settling it unblocks the import.
func TestPlan_Blocking(t *testing.T) {
	no := false
	group := func(id, name, more string) string {
		return fmt.Sprintf(`{"id":%q,"name":%q,"parent":%q,"classes":{}%s}`, id, name, rootID, more)
	}
	for kind, tt := range map[string]struct {
		groups string
		choice Choice // for group "a"
	}{
		"name-in-use":    {group("a", "Ours", ""), Choice{Name: "Theirs"}},
		"name-twice":     {group("a", "X", "") + "," + group("b", "X", `,"environment":"dev"`), Choice{Name: "Y"}},
		"name-missing":   {group("a", " ", ""), Choice{Name: "Y"}},
		"rule":           {group("a", "X", `,"rule":["~",["fact","a"],"^(?!b)"]`), Choice{Rule: json.RawMessage(`{"factPath":"a","operator":"~","value":"^[^b]"}`)}},
		"config-data":    {group("a", "X", `,"config_data":{"a b":{"c":1}}`), Choice{Include: &no}},
		"parent-missing": {`{"id":"a","name":"X","parent":"gone","classes":{}}`, Choice{Include: &no}},
	} {
		plan := planOf(t, []byte(`[`+tt.groups+`]`), Choices{}, nil)
		i := slices.IndexFunc(plan.Findings, func(f Finding) bool { return f.Kind == kind })
		if i < 0 || !plan.Findings[i].Blocking || !plan.blocked || plan.Findings[i].GroupID != "a" && kind != "name-twice" {
			t.Errorf("%s: blocked %v by %+v", kind, plan.blocked, plan.Findings)
			continue
		}
		if plan := planOf(t, []byte(`[`+tt.groups+`]`), Choices{Groups: map[string]Choice{"a": tt.choice}}, nil); plan.blocked {
			t.Errorf("%s: still blocked by %+v", kind, plan.Findings)
		}
	}
	for name, rule := range map[string]string{"an empty rule": `{"all":[]}`, "not a rule": `[1]`} {
		plan := planOf(t, []byte(`[`+group("a", "X", "")+`]`), Choices{Groups: map[string]Choice{"a": {Rule: json.RawMessage(rule)}}}, nil)
		if !plan.blocked {
			t.Errorf("%s in place of the group's own does not block", name)
		}
	}
	existing := []classifier.Group{{ID: 1, IsRoot: true}, {ID: 2, Name: "high", Priority: 1<<31 - 1}}
	plan, err := makePlan(t.Context(), parsed(t, []byte(`[`+group("a", "X", "")+`]`)), Choices{}, existing, nil)
	if err != nil || !plan.blocked || plan.kinds("X") != "no-nodes priority" {
		t.Errorf("no priority left: %v %+v", err, plan.Findings)
	}
}

func TestPlan_OtherFindings(t *testing.T) {
	check := func(_ context.Context, environment string, classes []classifier.Class) ([]classifier.ClassWarning, bool) {
		if classes[0].Name == "rocket" || environment != "space" {
			return nil, true
		}
		return []classifier.ClassWarning{{Kind: "class", Class: "payload"}}, true
	}
	plan := planOf(t, fixture(t, "documented.json"), Choices{}, check)
	if got := plan.kinds("Spaceship"); got != "class class-deleted" {
		t.Errorf("Spaceship: %s", got)
	}
	if g := plan.group("Webservers"); g.LeftOut != "infrastructure" {
		t.Errorf("a group with puppet_enterprise data is left out as %q", g.LeftOut)
	}
	plan = planOf(t, []byte(`[{"id":"`+rootID+`","name":"All Nodes","parent":"`+rootID+`","classes":{"motd":{}},"future":1},
		{"id":"a","name":"A","parent":"`+rootID+`","description":"d","classes":{"motd":{}},"rule":["~","name","db"]}]`), Choices{}, nil)
	if got := plan.kinds(RootGroupName) + "/" + plan.kinds("A"); got != "root unknown-field/description" {
		t.Errorf("findings: %s", got)
	}
	if root, a := plan.created(RootGroupName), plan.created("A"); root.Priority >= a.Priority || plan.group(RootGroupName).Nodes != 3 || *a.ParentID != 1 {
		t.Errorf("PE's root became %+v", root)
	}
}

func TestPlan_EnvironmentConflict(t *testing.T) {
	group := func(id, env string, trumps bool) string {
		return fmt.Sprintf(`{"id":%q,"name":%q,"parent":%q,"classes":{},"environment":%q,"environment_trumps":%v,"rule":["~","name","db"]}`, id, id, rootID, env, trumps)
	}
	for name, tt := range map[string][2]string{
		"neither overrides":   {group("a", "staging", false) + "," + group("b", "production", false), "a over b"},
		"one overrides":       {group("a", "staging", false) + "," + group("b", "production", true), ""},
		"both override":       {group("a", "staging", true) + "," + group("b", "test", true), "b over a"},
		"the same everywhere": {group("a", "staging", true) + "," + group("b", "staging", true), ""},
	} {
		plan := planOf(t, []byte(`[`+tt[0]+`]`), Choices{}, nil)
		got := ""
		for _, f := range plan.Findings {
			got += f.Group + " over " + strings.Join(f.Others, ",")
			if f.Kind != "environment-conflict" || f.Count != 2 {
				t.Errorf("%s: %+v", name, f)
			}
		}
		if got != tt[1] {
			t.Errorf("%s: %q, want %q", name, got, tt[1])
		}
		if tt[1] != "" {
			env := classifier.NewTree(append(consoleGroups(), plan.create...)).Classify("db9", nil).Environment
			if env == nil || *env != *plan.created(tt[1][:1]).Environment {
				t.Errorf("%s: the winner named is not the one that wins: %v", name, env)
			}
		}
	}
}
