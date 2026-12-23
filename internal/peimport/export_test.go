package peimport

import (
	"os"
	"strings"
	"testing"
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func parsed(t testing.TB, data []byte) *export {
	t.Helper()
	e, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestParse_Documented(t *testing.T) {
	e := parsed(t, fixture(t, "documented.json"))
	if len(e.groups) != 3 || len(e.top) != 3 || e.root != nil {
		t.Fatalf("%d groups, %d at the top, root %v", len(e.groups), len(e.top), e.root)
	}
	ship := e.byID["fc500c43-5065-469b-91fc-37ed0e500e82"]
	if ship.environment != "space" || strings.Join(ship.deleted, " ") != "payload" || len(ship.classes) != 2 {
		t.Errorf("the third group reads as %+v", ship)
	}
	e = parsed(t, fixture(t, "export.json"))
	if e.root == nil || len(e.top) != 6 || len(e.groups) != 13 {
		t.Errorf("root %v, %d at the top, %d groups", e.root, len(e.top), len(e.groups))
	}
}

func TestParse_Refuses(t *testing.T) {
	a := `"id":"a","name":"A","classes":{}`
	for name, tt := range map[string][2]string{
		"empty":              {``, "expected the JSON list"},
		"not JSON":           {`groups: []`, "expected the JSON list"},
		"an object":          {`{"id":"a"}`, "expected the JSON list"},
		"an empty list":      {`[]`, "expected the JSON list"},
		"another list":       {`[{"certname":"a"}]`, `group 1 of the list: it has no "id"`},
		"a PuppetDB list":    {`[{"id":"a","name":"b"}]`, `neither "classes" nor "parent"`},
		"a list of names":    {`["a"]`, "expected the JSON list"},
		"two lists":          {`[{` + a + `}] []`, "expected the JSON list"},
		"classes as a list":  {`[{"id":"a","name":"A","classes":["hunter2"]}]`, `"classes" is not of the expected type`},
		"the same id twice":  {`[{` + a + `,"parent":"r"},{` + a + `,"parent":"r"}]`, "two groups with the id a"},
		"two without parent": {`[{` + a + `},{"id":"b","name":"B","classes":{}}]`, "two groups without a parent"},
		"a loop":             {`[{` + a + `,"parent":"b"},{"id":"b","name":"B","classes":{},"parent":"a"}]`, "each other's parents"},
	} {
		_, err := parse([]byte(tt[0]))
		if err == nil || !strings.Contains(err.Error(), tt[1]) {
			t.Errorf("%s = %v, want %q", name, err, tt[1])
		} else if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: the error quotes a value: %v", name, err)
		}
	}
	e := parsed(t, []byte(`[{`+a+`,"parent":"r","new_in_2030":1}]`))
	if len(e.orphans) != 1 || strings.Join(e.groups[0].unknown, " ") != "new_in_2030" {
		t.Errorf("an unknown field and a missing parent read as %+v", e.groups[0])
	}
}

// Whatever the file, reading and planning it ends without a panic, and a
// plan that is not blocked has only groups the console would accept.
func FuzzImport(f *testing.F) {
	f.Add(fixture(f, "documented.json"))
	f.Add(fixture(f, "export.json"))
	f.Add([]byte(`[{"id":"a","name":"","classes":{"":null},"rule":["or",["=","name","x"],["not",[]]],"config_data":{"a":{"b":{}}}}]`))
	f.Fuzz(func(t *testing.T, data []byte) {
		e, err := parse(data)
		if err != nil {
			return
		}
		plan, err := makePlan(t.Context(), e, Choices{}, consoleGroups(), nil)
		if err != nil {
			t.Fatal(err)
		}
		plan.compare(e, consoleGroups(), testFleet())
		if !plan.blocked {
			acceptable(t, plan)
		}
	})
}
