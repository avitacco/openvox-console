// Package preview shows what a change to Puppet code would do to nodes
// before it reaches them (add-change-previews). Each node's catalog is
// compiled in a base and a candidate environment, back to back and with
// the same facts, and the two are compared. No node is contacted and
// nothing is stored on the Puppet server or in openvoxdb.
//
// A catalog holds its node's secrets in the clear. Whole catalogs stay in
// memory; what leaves this package is a Diff, whose every value has been
// through a redactor.
package preview

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"sort"
	"strings"

	"github.com/voxpupuli/enterprise-console/internal/taskcatalog"
)

// Kinds of change.
const (
	ChangeAdded   = "added"
	ChangeRemoved = "removed"
	ChangeChanged = "changed"
	// ContentsMissing is a file the candidate no longer serves.
	ContentsMissing = "missing"
)

const (
	// maxValue is the largest value shown. Past it a parameter is only
	// said to have changed.
	maxValue = 64 << 10
	// maxListed is the most resources one difference lists.
	maxListed = 1000
)

// Diff is what the candidate changes on a node, with every secret
// removed. Nodes whose Diffs are the same JSON are one group.
type Diff struct {
	Resources []ResourceChange `json:"resources,omitempty"`
	// Omitted counts the changed resources past maxListed.
	Omitted int `json:"omitted,omitempty"`
	// Error is the server's message for a catalog that does not compile;
	// a Diff has either it or Resources.
	Error string `json:"error,omitempty"`
}

// ResourceChange is one resource that differs.
type ResourceChange struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Exported bool   `json:"exported,omitempty"`
	Change   string `json:"change"`
	// Params are the parameters that differ, or all of them for a
	// resource that is added or removed.
	Params []ParamChange `json:"params,omitempty"`
	// Contents is set when a file the Puppet server serves for this
	// resource differs: "changed", or "missing" from the candidate.
	Contents string `json:"contents,omitempty"`
	// ContainedIn is set when the resource is otherwise unchanged and
	// only the class or defined type holding it differs.
	ContainedIn *Move `json:"containedIn,omitempty"`
}

// Move is where a resource was and is.
type Move struct {
	Old []string `json:"old"`
	New []string `json:"new"`
}

// ParamChange is one parameter that differs.
type ParamChange struct {
	Name   string `json:"name"`
	Change string `json:"change"`
	// Old and New are the values, absent when Hidden, Large or Lines says
	// why.
	Old any `json:"old,omitempty"`
	New any `json:"new,omitempty"`
	// Hidden is a secret: only that it differs is known here.
	Hidden bool `json:"hidden,omitempty"`
	// Large is a value over maxValue, or binary data.
	Large bool `json:"large,omitempty"`
	// Lines is the difference between two texts.
	Lines []Line `json:"lines,omitempty"`
}

// Unstable is a parameter that differs between two compiles of the same
// code with the same facts, so says nothing about a change to the code.
type Unstable struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	Param string `json:"param"`
}

// Served is a File resource whose content the Puppet server serves on
// both sides, to be checked by its checksum.
type Served struct {
	Type, Title     string
	Base, Candidate []string // paths, the first that exists is used
	Recursive       bool
}

// Comparison is everything found by comparing two catalogs.
type Comparison struct {
	changes map[string]*ResourceChange
	redact  *redactor
	// Served are the files still to be checked.
	Served []Served
	// EnvironmentOnly counts the parameters that differ in nothing but
	// the name of the environment. They will not once the code is merged,
	// so they are no change; the count is shown so they are not a secret.
	EnvironmentOnly int
}

// ignoredParams describe where a resource comes from, not what it does.
var ignoredParams = map[string]bool{"tag": true}

// relationships are sets: neither order nor the form of a single one
// matters.
var relationships = map[string]bool{"before": true, "require": true, "notify": true, "subscribe": true}

func resourceKey(typ, title string) string { return typ + "[" + title + "]" }

func index(c *taskcatalog.Catalog) map[string]*taskcatalog.Resource {
	out := make(map[string]*taskcatalog.Resource, len(c.Resources))
	for i := range c.Resources {
		r := &c.Resources[i]
		out[resourceKey(r.Type, r.Title)] = r
	}
	return out
}

// Compare finds what candidate changes from base. unstable parameters are
// left out.
func Compare(base, candidate *taskcatalog.Catalog, unstable map[Unstable]bool) *Comparison {
	c := &Comparison{changes: map[string]*ResourceChange{}, redact: newRedactor(base, candidate)}
	old, cur := index(base), index(candidate)
	envs := environments{base: base.Environment, candidate: candidate.Environment}

	// A resource named after the environment is the same resource.
	renamed := map[string]string{} // base key -> candidate key
	if envs.base != envs.candidate {
		byOldName := map[string]string{}
		for key := range cur {
			if old[key] == nil && strings.Contains(key, envs.candidate) {
				byOldName[strings.ReplaceAll(key, envs.candidate, envs.base)] = key
			}
		}
		for key := range old {
			if to, ok := byOldName[key]; ok && cur[key] == nil {
				renamed[key] = to
				c.EnvironmentOnly++
			}
		}
	}
	matched := make(map[string]bool, len(cur))
	for key, a := range old {
		curKey := key
		if to, ok := renamed[key]; ok {
			curKey = to
		}
		b := cur[curKey]
		if b == nil {
			c.changes[key] = c.whole(a, ChangeRemoved)
			continue
		}
		matched[curKey] = true
		if params := c.params(a, b, envs, unstable); len(params) > 0 {
			c.changes[key] = &ResourceChange{Type: a.Type, Title: a.Title, Exported: b.Exported, Change: ChangeChanged, Params: params}
		}
		if s, ok := served(a, b); ok {
			c.Served = append(c.Served, s)
		}
	}
	for key, b := range cur {
		if !matched[key] {
			c.changes[key] = c.whole(b, ChangeAdded)
		}
	}
	c.containment(base, candidate, old, cur, renamed)
	sort.Slice(c.Served, func(i, j int) bool { return c.Served[i].Title < c.Served[j].Title })
	return c
}

// whole is a resource on one side only.
func (c *Comparison) whole(r *taskcatalog.Resource, change string) *ResourceChange {
	out := &ResourceChange{Type: r.Type, Title: r.Title, Exported: r.Exported, Change: change}
	for name, value := range r.Parameters {
		if ignoredParams[name] {
			continue
		}
		p := ParamChange{Name: name, Change: change}
		switch shown := c.redact.value(value); {
		case isSecret(name, r):
			p.Hidden = true
		case size(shown) > maxValue || isBinary(value):
			p.Large = true
		case change == ChangeAdded:
			p.New = shown
		default:
			p.Old = shown
		}
		out.Params = append(out.Params, p)
	}
	sortParams(out.Params)
	return out
}

func (c *Comparison) params(a, b *taskcatalog.Resource, envs environments, unstable map[Unstable]bool) []ParamChange {
	names := map[string]bool{}
	for name := range a.Parameters {
		names[name] = true
	}
	for name := range b.Parameters {
		names[name] = true
	}
	var out []ParamChange
	for name := range names {
		if ignoredParams[name] {
			continue
		}
		old, hadOld := a.Parameters[name]
		cur, hasNew := b.Parameters[name]
		if relationships[name] {
			old, cur = asSet(old), asSet(cur)
		}
		if hadOld == hasNew && reflect.DeepEqual(old, cur) {
			continue
		}
		if unstable[Unstable{Type: a.Type, Title: a.Title, Param: name}] {
			continue
		}
		if hadOld && hasNew && envs.same(old, cur) {
			c.EnvironmentOnly++
			continue
		}
		out = append(out, c.param(name, a, b, old, cur, hadOld, hasNew))
	}
	if a.Exported != b.Exported {
		out = append(out, ParamChange{Name: "exported", Change: ChangeChanged, Old: a.Exported, New: b.Exported})
	}
	sortParams(out)
	return out
}

func (c *Comparison) param(name string, a, b *taskcatalog.Resource, old, cur any, hadOld, hasNew bool) ParamChange {
	p := ParamChange{Name: name, Change: ChangeChanged}
	switch {
	case !hadOld:
		p.Change = ChangeAdded
	case !hasNew:
		p.Change = ChangeRemoved
	}
	if isSecret(name, a, b) {
		p.Hidden = true
		return p
	}
	shownOld, shownNew := c.redact.value(old), c.redact.value(cur)
	oldText, oldIsText := old.(string)
	newText, newIsText := cur.(string)
	if size(shownOld) > maxValue || size(shownNew) > maxValue || isBinary(old) || isBinary(cur) {
		p.Large = true
		return p
	}
	if oldIsText && newIsText && (strings.Contains(oldText, "\n") || strings.Contains(newText, "\n")) {
		// Whole secrets first, since one can span lines; then the lines
		// that differ, compared before their settings are hidden, so that
		// a changed password still shows as a changed line.
		oldText, newText = c.redact.text(oldText), c.redact.text(newText)
		if oldText == newText {
			p.Hidden = true
			return p
		}
		p.Lines = diffLines(oldText, newText)
		for i := range p.Lines {
			p.Lines[i].Text = c.redact.setting(p.Lines[i].Text)
		}
		return p
	}
	if hadOld && hasNew && reflect.DeepEqual(shownOld, shownNew) {
		p.Hidden = true
		return p
	}
	p.Old, p.New = shownOld, shownNew
	return p
}

// containment reports resources that moved to another class or defined
// type and differ in nothing else. A mover whose old or new container is
// itself added or removed is still a move.
func (c *Comparison) containment(base, candidate *taskcatalog.Catalog, old, cur map[string]*taskcatalog.Resource, renamed map[string]string) {
	backTo := make(map[string]string, len(renamed))
	for from, to := range renamed {
		backTo[to] = from
	}
	holders := func(edges []taskcatalog.Edge, names map[string]string) map[string][]string {
		out := map[string][]string{}
		for _, e := range edges {
			source, target := e.Source, e.Target
			if n, ok := names[source]; ok {
				source = n
			}
			if n, ok := names[target]; ok {
				target = n
			}
			out[target] = append(out[target], source)
		}
		for _, sources := range out {
			sort.Strings(sources)
		}
		return out
	}
	was, is := holders(base.Edges, nil), holders(candidate.Edges, backTo)
	for key, r := range old {
		if c.changes[key] != nil || (cur[key] == nil && renamed[key] == "") || reflect.DeepEqual(was[key], is[key]) {
			continue
		}
		c.changes[key] = &ResourceChange{Type: r.Type, Title: r.Title, Exported: r.Exported, Change: ChangeChanged,
			ContainedIn: &Move{Old: c.names(was[key]), New: c.names(is[key])}}
	}
}

func (c *Comparison) names(in []string) []string {
	out := make([]string, len(in))
	for i, n := range in {
		out[i] = c.redact.text(n)
	}
	return out
}

// Contents records that a served file differs: ChangeChanged or
// ContentsMissing.
func (c *Comparison) Contents(s Served, how string) {
	key := resourceKey(s.Type, s.Title)
	change := c.changes[key]
	if change == nil {
		change = &ResourceChange{Type: s.Type, Title: s.Title, Change: ChangeChanged}
		c.changes[key] = change
	}
	change.Contents = how
	change.ContainedIn = nil
}

// Title is a resource's title as it may be shown.
func (c *Comparison) Title(s Served) string { return c.redact.text(s.Title) }

// Changed reports whether anything differs.
func (c *Comparison) Changed() bool { return len(c.changes) > 0 }

// Diff is the difference as it is stored.
func (c *Comparison) Diff() Diff {
	var d Diff
	for _, change := range c.changes {
		shown := *change
		shown.Title = c.redact.text(change.Title)
		d.Resources = append(d.Resources, shown)
	}
	sort.Slice(d.Resources, func(i, j int) bool {
		a, b := d.Resources[i], d.Resources[j]
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		if a.Title != b.Title {
			return a.Title < b.Title
		}
		return a.Change < b.Change
	})
	if len(d.Resources) > maxListed {
		d.Omitted = len(d.Resources) - maxListed
		d.Resources = d.Resources[:maxListed]
	}
	return d
}

// FailureDiff is the Diff of a catalog that does not compile. other is
// the side that does, if any: its secrets may be in the message.
func FailureDiff(message string, other *taskcatalog.Catalog) Diff {
	message = newRedactor(other).message(message)
	if len(message) > maxValue {
		message = strings.ToValidUTF8(message[:maxValue], "")
	}
	return Diff{Error: message}
}

// Encode returns d as stored, and its digest.
func (d Diff) Encode() (raw []byte, digest string, err error) {
	raw, err = json.Marshal(d)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}

// FindUnstable compares two compiles of the same code.
//
// The titles are as in the catalogs, for matching. Show returns them as
// they may be stored.
func FindUnstable(first, second *taskcatalog.Catalog) []Unstable {
	a, b := index(first), index(second)
	var out []Unstable
	for key, r := range a {
		other := b[key]
		if other == nil {
			continue
		}
		for name, value := range r.Parameters {
			if again, ok := other.Parameters[name]; !ok || !reflect.DeepEqual(value, again) {
				out = append(out, Unstable{Type: r.Type, Title: r.Title, Param: name})
			}
		}
		for name := range other.Parameters {
			if _, ok := r.Parameters[name]; !ok {
				out = append(out, Unstable{Type: r.Type, Title: r.Title, Param: name})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return resourceKey(out[i].Type, out[i].Title)+out[i].Param < resourceKey(out[j].Type, out[j].Title)+out[j].Param
	})
	return out
}

// Show removes the secrets of a catalog from the titles in list.
func Show(list []Unstable, c *taskcatalog.Catalog) []Unstable {
	r := newRedactor(c)
	out := make([]Unstable, len(list))
	for i, u := range list {
		out[i] = Unstable{Type: u.Type, Title: r.text(u.Title), Param: u.Param}
	}
	return out
}

// served returns a's file when both sides have it from the Puppet server.
func served(a, b *taskcatalog.Resource) (Served, bool) {
	if a.Type != "File" || a.Parameters["ensure"] == "absent" || b.Parameters["ensure"] == "absent" {
		return Served{}, false
	}
	s := Served{Type: a.Type, Title: a.Title, Base: sources(a), Candidate: sources(b), Recursive: recursive(a) || recursive(b)}
	return s, len(s.Base) > 0 && len(s.Candidate) > 0
}

func recursive(r *taskcatalog.Resource) bool {
	v := r.Parameters["recurse"]
	return v == true || v == "true" || v == "remote" || v == "inf"
}

// sources are the paths of a File's puppet:/// sources. One naming a
// server is left out: it is not this server's environment that decides.
func sources(r *taskcatalog.Resource) []string {
	list, ok := r.Parameters["source"].([]any)
	if !ok {
		list = []any{r.Parameters["source"]}
	}
	var out []string
	for _, item := range list {
		if s, ok := item.(string); ok {
			if path, ok := strings.CutPrefix(s, "puppet:///"); ok {
				out = append(out, path)
			}
		}
	}
	return out
}

// asSet is a relationship parameter as a sorted list.
func asSet(v any) any {
	var items []string
	switch v := v.(type) {
	case nil:
		return nil
	case string:
		items = []string{v}
	case []any:
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return v
			}
			items = append(items, s)
		}
	default:
		return v
	}
	sort.Strings(items)
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}

func sortParams(params []ParamChange) {
	sort.Slice(params, func(i, j int) bool { return params[i].Name < params[j].Name })
}

func size(v any) int {
	if s, ok := v.(string); ok {
		return len(s)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return maxValue + 1
	}
	return len(raw)
}

// environments are the names of the two environments compared.
type environments struct{ base, candidate string }

// same reports whether two values differ in nothing but the name of the
// environment each was compiled in.
func (e environments) same(old, cur any) bool {
	switch a := old.(type) {
	case string:
		b, ok := cur.(string)
		return ok && e.sameText(a, b)
	case []any:
		b, ok := cur.([]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for i := range a {
			if !e.same(a[i], b[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		b, ok := cur.(map[string]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for key, v := range a {
			other, ok := b[key]
			if !ok || !e.same(v, other) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(old, cur)
}

// sameText walks both texts, taking the two names for each other wherever
// they stand at the same place. Where the texts also agree letter by
// letter both ways on are tried: with "prod" and "production", either can
// be right.
func (e environments) sameText(a, b string) bool {
	type at struct{ a, b int }
	tried := map[at]bool{}
	left := []at{{}}
	for len(left) > 0 {
		p := left[len(left)-1]
		left = left[:len(left)-1]
		for {
			if p.a == len(a) || p.b == len(b) {
				if p.a == len(a) && p.b == len(b) {
					return true
				}
				break
			}
			if strings.HasPrefix(a[p.a:], e.base) && strings.HasPrefix(b[p.b:], e.candidate) {
				if tried[p] {
					break
				}
				tried[p] = true
				left = append(left, at{p.a + len(e.base), p.b + len(e.candidate)})
			}
			if a[p.a] != b[p.b] {
				break
			}
			p.a++
			p.b++
		}
	}
	return false
}
