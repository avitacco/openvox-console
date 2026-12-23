// Package peimport brings Puppet Enterprise's node groups into the console
// from the JSON its classifier API returns (add-pe-group-import). It turns
// an export and the caller's choices into a Plan: the groups that would be
// created, what does not carry over exactly, and which nodes it would
// change. The console never connects to PE.
//
// An export can hold passwords in class parameters. Nothing here logs or
// stores a value, and no finding or error quotes one.
package peimport

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// rootID is the id PE always gives its All Nodes group.
const rootID = "00000000-0000-4000-8000-000000000000"

// peGroup is one group of an export.
type peGroup struct {
	id, name, parent string
	environment      string
	trumps           bool
	description      string

	rule       any // nil when the group has none
	classes    map[string]map[string]any
	configData map[string]map[string]any
	variables  map[string]any
	deleted    []string // classes PE says its code no longer has
	unknown    []string // fields this package does not know

	children []*peGroup
}

func (g *peGroup) setsAnything() bool {
	return len(g.classes) > 0 || len(g.configData) > 0 || len(g.variables) > 0
}

// export is a parsed file: its groups in the order given, and the root,
// which may be missing.
type export struct {
	groups []*peGroup
	byID   map[string]*peGroup
	root   *peGroup
	// top holds the groups directly beneath the root, and orphans those
	// that name a parent the file does not have.
	top, orphans []*peGroup
}

var errNotExport = errors.New("this is not a Puppet Enterprise node group export: expected the JSON list that GET /classifier-api/v1/groups returns")

// parse reads an export. Errors name groups and fields, never values.
func parse(data []byte) (*export, error) {
	var raw []map[string]json.RawMessage
	if err := decode(data, &raw); err != nil || len(raw) == 0 {
		return nil, errNotExport
	}
	e := &export{byID: make(map[string]*peGroup, len(raw))}
	for i, fields := range raw {
		g, err := parseGroup(fields)
		if err != nil {
			return nil, fmt.Errorf("%w; group %d of the list: %w", errNotExport, i+1, err)
		}
		if e.byID[g.id] != nil {
			return nil, fmt.Errorf("the file has two groups with the id %s", g.id)
		}
		e.byID[g.id] = g
		e.groups = append(e.groups, g)
		if g.id == rootID || g.parent == "" || g.parent == g.id {
			if e.root != nil {
				return nil, fmt.Errorf("the file has two groups without a parent: %q and %q", e.root.name, g.name)
			}
			e.root = g
		}
	}
	for _, g := range e.groups {
		switch parent := e.byID[g.parent]; {
		case g == e.root:
		case parent == e.root && parent != nil, parent == nil && g.parent == rootID:
			e.top = append(e.top, g)
		case parent == nil:
			e.orphans = append(e.orphans, g)
		default:
			parent.children = append(parent.children, g)
		}
	}
	reached := 0
	var count func(gs []*peGroup)
	count = func(gs []*peGroup) {
		sort.SliceStable(gs, func(i, j int) bool { return gs[i].name < gs[j].name })
		for _, g := range gs {
			reached++
			count(g.children)
		}
	}
	count(e.top)
	count(e.orphans)
	if e.root != nil {
		reached++
	}
	if reached != len(e.groups) {
		return nil, errors.New("some groups in the file are each other's parents")
	}
	return e, nil
}

func decode(data []byte, into any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber() // so that a large whole number stays as written
	if err := d.Decode(into); err != nil {
		return err
	}
	if d.More() {
		return errors.New("more than one value")
	}
	return nil
}

func parseGroup(fields map[string]json.RawMessage) (*peGroup, error) {
	g := &peGroup{environment: "production"}
	var classes, configData map[string]map[string]any
	var deleted map[string]map[string]any
	var environment, parent, description *string
	known := map[string]any{
		"id": &g.id, "name": &g.name, "parent": &parent, "environment": &environment,
		"environment_trumps": &g.trumps, "description": &description, "rule": &g.rule,
		"classes": &classes, "config_data": &configData, "variables": &g.variables, "deleted": &deleted,
		"last_edited": new(any), "serial_number": new(any),
	}
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		into, ok := known[name]
		if !ok {
			g.unknown = append(g.unknown, name)
			continue
		}
		if err := decode(fields[name], into); err != nil {
			return nil, fmt.Errorf("its %q is not of the expected type", name)
		}
	}
	for _, name := range []string{"id", "name"} {
		if fields[name] == nil {
			return nil, fmt.Errorf("it has no %q", name)
		}
	}
	if g.id == "" {
		return nil, errors.New(`its "id" is empty`)
	}
	if fields["classes"] == nil && fields["parent"] == nil {
		return nil, errors.New(`it has neither "classes" nor "parent"`)
	}
	g.classes, g.configData = classes, configData
	if environment != nil && *environment != "" {
		g.environment = *environment
	}
	if parent != nil {
		g.parent = *parent
	}
	if description != nil {
		g.description = *description
	}
	for class, marks := range deleted {
		if marks["puppetlabs.classifier/deleted"] == true {
			g.deleted = append(g.deleted, class)
		}
	}
	sort.Strings(g.deleted)
	return g, nil
}
