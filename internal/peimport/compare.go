package peimport

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/voxpupuli/enterprise-console/internal/classifier"
	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
)

// Effect is what an import would change for the nodes the console knows.
type Effect struct {
	KnownNodes int          `json:"knownNodes"`
	Changed    []NodeChange `json:"changed"`
}

// NodeChange is how one node's classification would change: names, never
// values.
type NodeChange struct {
	Certname     string   `json:"certname"`
	AddedClasses []string `json:"addedClasses,omitempty"`
	// Changed names class parameters, variables and data that would be set
	// or get another value.
	Changed     []string           `json:"changed,omitempty"`
	Environment *EnvironmentChange `json:"environment,omitempty"`
}

// EnvironmentChange is the environment a node is given. Empty is none: the
// node runs the one it asks for.
type EnvironmentChange struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

func same(a, b any) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && string(x) == string(y)
}

func change(before, after classifier.Classification) (NodeChange, bool) {
	var c NodeChange
	compare := func(prefix string, before, after map[string]any) {
		for _, name := range sortedKeys(after) {
			old, had := before[name]
			if !had || !same(old, after[name]) {
				c.Changed = append(c.Changed, prefix+name)
			}
		}
	}
	for _, class := range sortedKeys(after.Classes) {
		old, had := before.Classes[class]
		if !had {
			c.AddedClasses = append(c.AddedClasses, class)
			continue
		}
		compare(class+"::", old, after.Classes[class])
	}
	compare("$", before.Parameters, after.Parameters)
	compare("", before.ConfigData, after.ConfigData)
	name := func(e *string) string {
		if e == nil {
			return ""
		}
		return *e
	}
	if name(before.Environment) != name(after.Environment) {
		c.Environment = &EnvironmentChange{name(before.Environment), name(after.Environment)}
	}
	return c, len(c.AddedClasses) > 0 || len(c.Changed) > 0 || c.Environment != nil
}

// compare fills in the plan's effect on fleet, how many nodes each group
// would have, and the values Puppet Enterprise would report as conflicting.
func (plan *Plan) compare(e *export, existing []classifier.Group, fleet []openvoxdb.NodeAllFacts) {
	before := classifier.NewTree(existing)
	after := classifier.NewTree(append(slices.Clone(existing), plan.create...))
	index := map[int64]int{} // a created group's place in plan.Groups
	for i := range plan.Groups {
		index[-int64(i+1)] = i
	}
	plan.Effect = Effect{KnownNodes: len(fleet), Changed: []NodeChange{}}
	found := conflicts{}
	// What a node gets depends only on which groups it is in, so nodes in
	// the same ones share the work.
	type outcome struct {
		change   NodeChange
		changed  bool
		imported []classifier.Group
		nodes    int
	}
	outcomes := map[string]*outcome{}
	for _, node := range fleet {
		groups := after.Matching(node.Certname, node.Facts)
		var key strings.Builder
		for _, g := range groups {
			fmt.Fprint(&key, g.ID, " ")
		}
		o := outcomes[key.String()]
		if o == nil {
			o = &outcome{}
			o.change, o.changed = change(before.Classify(node.Certname, node.Facts), after.Classify(node.Certname, node.Facts))
			for _, g := range groups {
				if _, ok := index[g.ID]; ok {
					o.imported = append(o.imported, g)
				}
			}
			outcomes[key.String()] = o
		}
		o.nodes++
		if o.changed {
			c := o.change
			c.Certname = node.Certname
			plan.Effect.Changed = append(plan.Effect.Changed, c)
		}
	}
	for _, o := range outcomes {
		for _, g := range o.imported {
			plan.Groups[index[g.ID]].Nodes += o.nodes
		}
		found.add(e, plan, index, o.imported, o.nodes)
	}
	sort.Slice(plan.Effect.Changed, func(i, j int) bool { return plan.Effect.Changed[i].Certname < plan.Effect.Changed[j].Certname })
	plan.Findings = append(plan.Findings, found.findings()...)
}

// conflicts are the disagreements between unrelated imported groups, by
// what they disagree on and which groups they are.
type conflicts map[string]*Finding

type setting struct {
	group  classifier.Group
	value  any
	trumps bool
}

// add notes the conflicts of a number of nodes. groups are the imported
// ones they are in, in the order they apply, so the last to set something
// wins.
func (c conflicts) add(e *export, plan *Plan, index map[int64]int, groups []classifier.Group, nodes int) {
	parents := map[int64]int64{}
	for _, g := range groups {
		parents[g.ID] = *g.ParentID
	}
	set := map[string][]setting{}
	const environment = "\x00environment"
	for _, g := range groups {
		pe := e.byID[plan.Groups[index[g.ID]].ID]
		if pe == e.root {
			continue // above all the others in PE, so never in conflict with them
		}
		put := func(key string, value any) { set[key] = append(set[key], setting{g, value, pe.trumps}) }
		for _, class := range g.Classes {
			for param, value := range class.Parameters {
				put(class.Name+"::"+param, value)
			}
		}
		for name, value := range g.Parameters {
			put("$"+name, value)
		}
		for key, value := range g.ConfigData {
			put(key+" (configuration data)", value)
		}
		put(environment, pe.environment)
	}
	for key, all := range set {
		if len(all) < 2 {
			continue
		}
		// A group beneath another replaces its value, so only the lowest
		// of each line count.
		replaced := map[int64]bool{}
		for _, s := range all {
			for id, ok := parents[s.group.ID]; ok && !replaced[id]; id, ok = parents[id] {
				replaced[id] = true
			}
		}
		var lowest []setting
		trumps := false
		for _, s := range all {
			if !replaced[s.group.ID] {
				lowest = append(lowest, s)
				trumps = trumps || s.trumps
			}
		}
		if key == environment && trumps {
			lowest = slices.DeleteFunc(lowest, func(s setting) bool { return !s.trumps })
		}
		if !slices.ContainsFunc(lowest, func(s setting) bool { return !same(s.value, lowest[0].value) }) {
			continue
		}
		winner := lowest[len(lowest)-1]
		if key == environment {
			// One left to inherit its environment does not take part here.
			for _, s := range lowest {
				if s.group.Environment != nil {
					winner = s
				}
			}
		}
		id := key
		for _, s := range lowest {
			id += fmt.Sprint(" ", s.group.ID)
		}
		f := c[id]
		if f == nil {
			f = &Finding{Kind: "conflict", GroupID: plan.Groups[index[winner.group.ID]].ID, Group: winner.group.Name, Subject: key}
			if key == environment {
				f.Kind, f.Subject = "environment-conflict", ""
			}
			for _, s := range lowest {
				if s.group.ID != winner.group.ID {
					f.Others = append(f.Others, s.group.Name)
				}
			}
			c[id] = f
		}
		f.Count += nodes
	}
}

func (c conflicts) findings() []Finding {
	out := make([]Finding, 0, len(c))
	for _, id := range sortedKeys(c) {
		f := *c[id]
		what := f.Subject
		if f.Kind == "environment-conflict" {
			what = "the environment"
		}
		f.Message = fmt.Sprintf("it and %s set %s differently for %d known nodes: Puppet Enterprise would report an error, here %s wins",
			strings.Join(f.Others, ", "), what, f.Count, f.Group)
		out = append(out, f)
	}
	return out
}
