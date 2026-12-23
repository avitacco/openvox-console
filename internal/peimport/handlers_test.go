package peimport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/classifier"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
)

type fakeStore struct {
	groups []classifier.Group
	// late is what a check sees, when another user got in between.
	late    []classifier.Group
	created []classifier.Group
	err     error
}

func (s *fakeStore) ListAllGroups(context.Context) ([]classifier.Group, error) { return s.groups, nil }

func (s *fakeStore) CreateGroups(_ context.Context, groups []classifier.Group, check func([]classifier.Group) error) ([]classifier.Group, error) {
	stored := s.groups
	if s.late != nil {
		stored = s.late
	}
	if err := check(stored); err != nil {
		return nil, err
	}
	if s.err != nil {
		return nil, s.err
	}
	s.created = groups
	return groups, nil
}

type fakeNodes []openvoxdb.NodeAllFacts

func (n fakeNodes) FleetFacts(context.Context) ([]openvoxdb.NodeAllFacts, error) { return n, nil }

func TestHandlers(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)

	store := &fakeStore{groups: consoleGroups()}
	var records []string
	scope := nodescope.Everything()
	mux := http.NewServeMux()
	NewHandlers(store, fakeNodes(testFleet()), nil, func(*http.Request) (nodescope.Scope, error) { return scope, nil },
		func(_ *http.Request, action, summary string) { records = append(records, action+" "+summary) },
		func(_ *http.Request, e auditlog.Event) { records = append(records, fmt.Sprintf("audit %+v", e)) },
	).Register(mux, func(permission string, next http.HandlerFunc) http.HandlerFunc {
		if permission != "classifier:write" {
			t.Errorf("a route asks for %s", permission)
		}
		return next
	})
	send := func(path string, body string) (int, map[string]any) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/groups/import/pe"+path, strings.NewReader(body)))
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(rec.Body.String(), "hunter2") {
			t.Errorf("%s answers with a value of the export", path)
		}
		return rec.Code, out
	}
	body := func(more string) string { return `{"export":` + string(fixture(t, "export.json")) + more + `}` }

	code, plan := send("/preview", body(""))
	digest, _ := plan["digest"].(string)
	if code != http.StatusOK || digest == "" || len(records) != 0 || store.created != nil {
		t.Fatalf("preview = %d, digest %q, recorded %v", code, digest, records)
	}
	with := func(more string) string { return body(`,"digest":"` + digest + `"` + more) }

	refused := func(step, path, request string, wantCode int, wantReason string) {
		t.Helper()
		code, out := send(path, request)
		if code != wantCode || fmt.Sprint(out["reason"]) != wantReason || store.created != nil {
			t.Errorf("%s = %d %v, want %d %s", step, code, out, wantCode, wantReason)
		}
	}
	refused("without a digest", "", body(`,"confirm":true`), 409, "changed")
	refused("other choices", "", with(`,"confirm":true,"choices":{"groups":{"`+webID+`":{"name":"Z"}}}`), 409, "changed")
	refused("nodes change, not confirmed", "", with(""), 409, "unconfirmed")
	refused("not an export", "/preview", `{"export":{"a":"hunter2"}}`, 400, "export")
	refused("no body", "/preview", `hunter2`, 400, "<nil>")
	refused("too large", "/preview", `{"export":["`+strings.Repeat("x", MaxBytes)+`"]}`, 413, "size")

	store.late = append(consoleGroups(), classifier.Group{ID: 9, Name: "new"})
	refused("a group added since the plan", "", with(`,"confirm":true`), 409, "changed")
	store.groups = store.late
	refused("a group added since the preview", "", with(`,"confirm":true`), 409, "changed")
	store.groups, store.late = consoleGroups(), nil
	store.err = errors.New("the database went away")
	refused("a failure", "", with(`,"confirm":true`), 502, "<nil>")
	store.err = nil

	scope = nodescope.Of("db1.example.com")
	refused("a limited caller previewing", "/preview", body(""), 403, "scope")
	refused("a limited caller importing", "", with(`,"confirm":true`), 403, "scope")
	scope = nodescope.Everything()

	blocked := `{"export":[{"id":"a","name":"Ours","parent":"` + rootID + `","classes":{}}]`
	_, plan = send("/preview", blocked+"}")
	refused("a blocked import", "", blocked+`,"digest":"`+fmt.Sprint(plan["digest"])+`","confirm":true}`, 409, "blocked")
	nothing := `{"export":[{"id":"a","name":"X","parent":"` + rootID + `","classes":{}}],"choices":{"groups":{"a":{"include":false}}}`
	_, plan = send("/preview", nothing+"}")
	refused("nothing selected", "", nothing+`,"digest":"`+fmt.Sprint(plan["digest"])+`"}`, 400, "empty")
	if len(records) != 0 {
		t.Errorf("refusals were recorded: %v", records)
	}

	code, out := send("", with(`,"confirm":true`))
	if code != http.StatusCreated || len(out["groups"].([]any)) != 10 || len(store.created) != 10 {
		t.Fatalf("import = %d %v", code, out)
	}
	all := strings.Join(records, "\n")
	if len(records) != 2 || !strings.Contains(records[0], "imported 10 node groups") || strings.Count(all, "Webservers") != 2 || !strings.Contains(records[1], "count:10") {
		t.Errorf("recorded %s", all)
	}
	if strings.Contains(all+logged.String(), "hunter2") || strings.Contains(all+logged.String(), "bofh") {
		t.Errorf("a value was logged: %s %s", all, logged.String())
	}
}
