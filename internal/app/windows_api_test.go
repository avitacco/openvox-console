package app_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/rbac"
	"github.com/voxpupuli/enterprise-console/internal/testapp"
)

func TestWindows_AgentTokensCannotOverride(t *testing.T) {
	for _, p := range []string{"windows:override", "windows:manage"} {
		if slices.Contains(rbac.AgentPermissions, p) {
			t.Errorf("an agent token may carry %s", p)
		}
	}
}

// Who may attach windows to which groups, and override them, through the
// whole application.
func TestWindows_ManagersAndOverriders(t *testing.T) {
	cluster := testapp.NewCluster(t)
	backends := fakeOpenvoxdb(t, cluster)
	auditPath := filepath.Join(t.TempDir(), "audit.log")
	inst := cluster.Start(testapp.Config{Env: map[string]string{"CONSOLE_OPENVOXDB_URL": backends.URL, "CONSOLE_AUDIT_LOG_PATH": auditPath}})
	c := sweepClient{t: t, inst: inst}
	admin := inst.Login(t, testapp.BootstrapAdminUser, testapp.BootstrapAdminPassword)

	type idOnly struct {
		ID int64 `json:"id"`
	}
	group := func(name, role string, priority int, parent *int64) int64 {
		var g idOnly
		body := map[string]any{"name": name, "priority": priority, "rule": []map[string]string{{"factPath": "role", "operator": "=", "value": role}}}
		if parent != nil {
			body["parentId"] = *parent
		}
		c.send(http.MethodPost, "/api/v1/groups", admin, body, &g)
		return g.ID
	}
	web := group("win-web", "web", 10, nil)
	webChild := group("win-web-child", "web", 11, &web)
	db := group("win-db", "db", 20, nil)

	user := func(name string, permissions ...string) string {
		var role, u idOnly
		c.send(http.MethodPost, "/api/v1/roles", admin, map[string]any{"name": name, "permissions": permissions, "nodeGroups": []int64{web}}, &role)
		c.send(http.MethodPost, "/api/v1/users", admin, map[string]string{"username": name, "password": name + "-password"}, &u)
		c.send(http.MethodPost, fmt.Sprintf("/api/v1/users/%d/roles/%d", u.ID, role.ID), admin, nil, nil)
		return inst.Login(t, name, name+"-password")
	}
	manager := user("win-manager", "orchestrator:read", "orchestrator:run", "windows:manage")
	overrider := user("win-overrider", "orchestrator:read", "orchestrator:run", "windows:override")

	// A blackout under way now, for the next days, in whatever zone.
	blackout := func(name string, groups ...int64) map[string]any {
		return map[string]any{"name": name, "kind": "blackout", "covers": "all", "groupIds": groups, "timeZone": "UTC", "recurrence": "once",
			"date": time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly), "startTime": "00:00", "durationMinutes": 5 * 24 * 60}
	}
	const path = "/api/v1/windows"

	if code, body := c.do(http.MethodPost, path, manager, blackout("other team", db)); code != http.StatusForbidden || !strings.Contains(body, "win-db") {
		t.Errorf("a manager of Web attaching to Databases = %d %s", code, body)
	}
	if code, body := c.do(http.MethodPost, path, overrider, blackout("no permission", web)); code != http.StatusForbidden {
		t.Errorf("without windows:manage = %d %s", code, body)
	}
	bad := blackout("bad zone", web)
	bad["timeZone"] = "Mars/Olympus"
	if code, body := c.do(http.MethodPost, path, manager, bad); code != http.StatusBadRequest || !strings.Contains(body, `"field":"timeZone"`) {
		t.Errorf("unknown zone = %d %s", code, body)
	}

	var own, shared idOnly
	c.send(http.MethodPost, path, manager, blackout("freeze", webChild), &own)
	c.send(http.MethodPost, path, admin, blackout("everyone", web, db), &shared)
	ownPath, sharedPath := fmt.Sprintf("%s/%d", path, own.ID), fmt.Sprintf("%s/%d", path, shared.ID)
	if code, body := c.do(http.MethodPost, path, manager, blackout("freeze", web)); code != http.StatusBadRequest || !strings.Contains(body, `"field":"name"`) {
		t.Errorf("a second window of the same name = %d %s", code, body)
	}
	// One attached elsewhere too is not the manager's to change, even to
	// something within their groups.
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		if code, body := c.do(method, sharedPath, manager, blackout("everyone", web)); code != http.StatusForbidden {
			t.Errorf("%s of a window also attached elsewhere = %d %s", method, code, body)
		}
	}
	if code, body := c.do(http.MethodPut, ownPath, manager, blackout("change freeze", web)); code != http.StatusOK || !strings.Contains(body, `"active":true`) {
		t.Errorf("changing their own = %d %s", code, body)
	}
	if code, body := c.do(http.MethodDelete, sharedPath, admin, nil); code != http.StatusNoContent {
		t.Errorf("admin delete = %d %s", code, body)
	}
	if code, _ := c.do(http.MethodDelete, sharedPath, admin, nil); code != http.StatusNotFound {
		t.Errorf("deleting it again = %d", code)
	}

	// The group cannot be deleted from under it.
	if code, body := c.do(http.MethodDelete, fmt.Sprintf("/api/v1/groups/%d", webChild), admin, nil); code != http.StatusNoContent {
		t.Errorf("deleting a group without a window = %d %s", code, body)
	}
	if code, body := c.do(http.MethodDelete, fmt.Sprintf("/api/v1/groups/%d", web), admin, nil); code != http.StatusConflict {
		t.Errorf("deleting a group in use = %d %s", code, body)
	} else if !strings.Contains(body, "change freeze") {
		t.Logf("refused for another reason first: %s", body) // granted to roles
	}

	// Running on the node: refused, forbidden to override, overridden.
	run := func(token string, reason any) (int, string) {
		body := map[string]any{"targets": []string{visibleNode}}
		if reason != nil {
			body["overrideReason"] = reason
		}
		return c.do(http.MethodPost, "/api/v1/orchestrator/runs", token, body)
	}
	if code, body := run(manager, nil); code != http.StatusConflict || !strings.Contains(body, "change freeze") {
		t.Errorf("run in a blackout = %d %s", code, body)
	}
	if code, body := run(manager, "please"); code != http.StatusForbidden {
		t.Errorf("override without windows:override = %d %s", code, body)
	}
	if code, body := run(overrider, "outage 42"); code != http.StatusOK || !strings.Contains(body, "outage 42") {
		t.Errorf("override = %d %s", code, body)
	}
	if code, body := c.get(path+"/nodes/"+visibleNode, manager); code != http.StatusOK || !strings.Contains(body, `"open":false`) || !strings.Contains(body, "change freeze") {
		t.Errorf("node state = %d %s", code, body)
	}
	if code, _ := c.get(path+"/nodes/"+hiddenNode, manager); code != http.StatusNotFound {
		t.Errorf("another team's node = %d, want 404", code)
	}

	// Every change, and the override with its reason, is on record.
	trail, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"window.created", "window.updated", "window.deleted", "outage 42"} {
		if !strings.Contains(string(trail), want) {
			t.Errorf("the audit log lacks %q", want)
		}
	}
	_, activity := c.get("/api/v1/audit-log", admin)
	for _, want := range []string{"window.created", "window.updated", "window.deleted", "change freeze"} {
		if !strings.Contains(activity, want) {
			t.Errorf("the activity log lacks %q: %s", want, activity)
		}
	}
}
