package app_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/testapp"
)

// An export goes in through the whole application, classifies a node, and
// is refused to a caller limited to some nodes.
func TestPEImport(t *testing.T) {
	cluster := testapp.NewCluster(t)
	backends := fakeOpenvoxdb(t, cluster)
	inst := cluster.Start(testapp.Config{Env: map[string]string{"CONSOLE_OPENVOXDB_URL": backends.URL}})
	c := sweepClient{t: t, inst: inst}
	admin := inst.Login(t, testapp.BootstrapAdminUser, testapp.BootstrapAdminPassword)
	export, err := os.ReadFile("../peimport/testdata/export.json")
	if err != nil {
		t.Fatal(err)
	}
	const importPath = "/api/v1/groups/import/pe"
	body := map[string]any{"export": json.RawMessage(export)}

	type idOnly struct {
		ID int64 `json:"id"`
	}
	var group, role, user idOnly
	c.send(http.MethodPost, "/api/v1/groups", admin, map[string]any{"name": "some", "priority": 10, "pins": []string{visibleNode}}, &group)
	c.send(http.MethodPost, "/api/v1/roles", admin, map[string]any{"name": "some", "nodeGroups": []int64{group.ID}, "permissions": []string{"classifier:read", "classifier:write"}}, &role)
	c.send(http.MethodPost, "/api/v1/users", admin, map[string]string{"username": "limited", "password": "limited-password"}, &user)
	c.send(http.MethodPost, fmt.Sprintf("/api/v1/users/%d/roles/%d", user.ID, role.ID), admin, nil, nil)
	limited := inst.Login(t, "limited", "limited-password")
	for _, path := range []string{importPath + "/preview", importPath} {
		if code, text := c.do(http.MethodPost, path, limited, body); code != http.StatusForbidden || strings.Contains(text, hiddenNode) {
			t.Errorf("a limited caller at %s = %d %s", path, code, text)
		}
	}

	code, text := c.do(http.MethodPost, importPath+"/preview", admin, body)
	var plan struct {
		Digest string
		Effect struct{ KnownNodes int }
	}
	if err := json.Unmarshal([]byte(text), &plan); err != nil || code != http.StatusOK || plan.Effect.KnownNodes != 2 {
		t.Fatalf("preview = %d %s", code, text)
	}
	body["digest"], body["confirm"] = plan.Digest, true
	if code, text := c.do(http.MethodPost, importPath, admin, body); code != http.StatusCreated {
		t.Fatalf("import = %d %s", code, text)
	}
	if code, text := c.do(http.MethodPost, importPath, admin, body); code != http.StatusConflict {
		t.Errorf("importing it again = %d %s", code, text)
	}
	if _, text := c.get("/api/v1/groups?all=true", admin); !strings.Contains(text, `"Web and proxies"`) || strings.Contains(text, "PE Master") {
		t.Errorf("groups after the import: %s", text)
	}
}
