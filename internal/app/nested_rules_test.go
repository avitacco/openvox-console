package app_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/testapp"
)

// A role granted on a group with a nested rule reaches exactly that
// group's nodes, through the whole application.
func TestNodeScope_NestedRule(t *testing.T) {
	cluster := testapp.NewCluster(t)
	backends := fakeOpenvoxdb(t, cluster)
	inst := cluster.Start(testapp.Config{Env: map[string]string{"CONSOLE_OPENVOXDB_URL": backends.URL}})
	c := sweepClient{t: t, inst: inst}
	admin := inst.Login(t, testapp.BootstrapAdminUser, testapp.BootstrapAdminPassword)

	type idOnly struct {
		ID int64 `json:"id"`
	}
	// Web by its fact or its certname, and not a db.
	const rule = `{"all":[{"any":[{"factPath":"role","operator":"=","value":"web"},{"path":["trusted","certname"],"operator":"~","value":"^hidden-"}]},` +
		`{"not":{"factPath":"role","operator":"=","value":"db"}}]}`
	tree := func(text string) map[string]any {
		return map[string]any{"name": "nested-web", "priority": 10, "ruleTree": json.RawMessage(text)}
	}
	var group, role, user idOnly
	c.send(http.MethodPost, "/api/v1/groups", admin, tree(rule), &group)
	c.send(http.MethodPost, "/api/v1/roles", admin, map[string]any{"name": "nested-web", "nodeGroups": []int64{group.ID},
		"permissions": []string{"nodes:read", "classifier:read", "classifier:write", "orchestrator:read", "orchestrator:run"}}, &role)
	c.send(http.MethodPost, "/api/v1/users", admin, map[string]string{"username": "nested", "password": "nested-password"}, &user)
	c.send(http.MethodPost, fmt.Sprintf("/api/v1/users/%d/roles/%d", user.ID, role.ID), admin, nil, nil)
	scoped := inst.Login(t, "nested", "nested-password")

	if code, body := c.get("/api/v1/nodes", scoped); code != http.StatusOK || !strings.Contains(body, visibleNode) || strings.Contains(body, hiddenNode) {
		t.Errorf("nodes = %d %s", code, body)
	}
	if _, body := c.get("/api/v1/nodes/"+hiddenNode, scoped); strings.Contains(body, "hidden-fact-value") {
		t.Errorf("the node the rule excludes shows its facts: %s", body)
	}
	run := func(node string) int {
		code, _ := c.do(http.MethodPost, "/api/v1/orchestrator/runs", scoped, map[string]any{"targets": []string{node}})
		return code
	}
	if code := run(visibleNode); code != http.StatusOK {
		t.Errorf("run inside the group = %d", code)
	}
	if code := run(hiddenNode); code != http.StatusForbidden {
		t.Errorf("run outside the group = %d, want 403", code)
	}

	// Trying a rule out tells of the caller's own nodes only.
	everyone := tree(`{"factPath":"role","operator":"~","value":"."}`)
	if code, body := c.do(http.MethodPost, "/api/v1/groups/preview", scoped, everyone); code != http.StatusOK || !strings.Contains(body, `"nodes":1`) || strings.Contains(body, hiddenNode) {
		t.Errorf("scoped preview = %d %s", code, body)
	}
	if code, body := c.do(http.MethodPost, "/api/v1/groups/preview", admin, everyone); code != http.StatusOK || !strings.Contains(body, `"nodes":2`) {
		t.Errorf("admin preview = %d %s", code, body)
	}
}
