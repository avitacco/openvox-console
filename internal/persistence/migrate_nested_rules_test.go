package persistence

import (
	"strings"
	"testing"
)

func TestMigrate_NestedGroupRules_UpDownUp(t *testing.T) {
	dsn := scratchDatabase(t, testDSN(t))
	migrateTo(t, dsn, 44)
	group := func(name string, priority, mode string) string {
		return `INSERT INTO node_groups (name, priority, rule_match, parent_id) SELECT '` + name + `', ` + priority + `, '` + mode + `', id FROM node_groups WHERE is_root`
	}
	condition := func(name, path, operator, value string) string {
		return `INSERT INTO node_group_rule_conditions (group_id, fact_path, operator, value) SELECT id, '` + path + `', '` + operator + `', '` + value + `' FROM node_groups WHERE name = '` + name + `'`
	}
	execSQL(t, dsn,
		group("both", "1", "all"), group("either", "2", "any"), group("none", "3", "any"),
		condition("both", "os.family", "=", `Red"Hat`), condition("either", "role", "~", `^w\d`),
		condition("both", "role", "!=", ""), condition("either", "a.b", ">", "3"),
	)
	is := func(name, rule string) string {
		return `DO $$ BEGIN IF (SELECT rule FROM node_groups WHERE name = '` + name + `') IS DISTINCT FROM ` + rule + ` THEN
			RAISE EXCEPTION '` + name + ` holds %', (SELECT rule FROM node_groups WHERE name = '` + name + `'); END IF; END $$`
	}
	converted := []string{
		is("both", `'{"all":[{"factPath":"os.family","operator":"=","value":"Red\"Hat"},{"factPath":"role","operator":"!=","value":""}]}'::jsonb`),
		is("either", `'{"any":[{"factPath":"role","operator":"~","value":"^w\\d"},{"factPath":"a.b","operator":">","value":"3"}]}'::jsonb`),
		is("none", `NULL::jsonb`), is("All Nodes", `NULL::jsonb`),
	}
	migrateTo(t, dsn, 45)
	execSQL(t, dsn, converted...)

	// Every shape the old form cannot hold stops the way down, by name,
	// and changes nothing.
	for name, rule := range map[string]string{
		"a not":              `{"not":{"factPath":"a","operator":"=","value":"1"}}`,
		"a nested any":       `{"all":[{"any":[{"factPath":"a","operator":"=","value":"1"}]}]}`,
		"a fact by its list": `{"all":[{"path":["trusted","extensions","1.2"],"operator":"=","value":"1"}]}`,
	} {
		execSQL(t, dsn, `UPDATE node_groups SET rule = '`+rule+`' WHERE name = 'none'`)
		down, err := migrationsFS.ReadFile("migrations/000045_nested_group_rules.down.sql")
		if err != nil {
			t.Fatal(err)
		}
		if err := tryExecSQL(dsn, string(down)); err == nil || !strings.Contains(err.Error(), "none") {
			t.Errorf("%s: going down = %v, want a refusal naming the group", name, err)
		}
		if tableExists(t, dsn, "node_group_rule_conditions") {
			t.Fatalf("%s: the refused migration left its table behind", name)
		}
	}

	execSQL(t, dsn, `UPDATE node_groups SET rule = '{"factPath":"a","operator":"=","value":"1"}' WHERE name = 'none'`)
	migrateTo(t, dsn, 44)
	execSQL(t, dsn, `DO $$ BEGIN
		IF (SELECT string_agg(g.name || ' ' || rule_match || ' ' || fact_path || operator || value, ',' ORDER BY g.priority, c.id)
		      FROM node_group_rule_conditions c JOIN node_groups g ON g.id = c.group_id)
		   <> 'both all os.family=Red"Hat,both all role!=,either any role~^w\d,either any a.b>3,none all a=1'
		THEN RAISE EXCEPTION 'down lost something'; END IF; END $$`,
		`DELETE FROM node_group_rule_conditions WHERE group_id = (SELECT id FROM node_groups WHERE name = 'none')`)
	migrateTo(t, dsn, 45)
	execSQL(t, dsn, converted...)
}
