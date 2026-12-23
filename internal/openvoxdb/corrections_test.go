package openvoxdb

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The queries themselves were run against a real openvoxdb: see
// add-policy-compliance's evidence. These pin what they ask.
func TestCorrections_Queries(t *testing.T) {
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Query string }
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		got = append(got, body.Query)
		_, _ = w.Write([]byte(`[{"certname":"n1","count":3,"max":"2026-12-23T13:40:38.386Z","resource_type":"File","resource_title":"/etc/app.conf","report":"abc"}]`))
	}))
	defer server.Close()
	c := &Client{baseURL: server.URL, http: server.Client()}
	ctx := context.Background()
	since := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)

	if nodes, err := c.CorrectedNodes(ctx); err != nil || !nodes["n1"] || len(nodes) != 1 {
		t.Fatalf("CorrectedNodes = %v, %v", nodes, err)
	}
	if _, err := c.NodesWithEvents(ctx); err != nil {
		t.Fatal(err)
	}
	if list, err := c.Corrections(ctx, since); err != nil || len(list) != 1 || list[0].Count != 3 || list[0].Last.IsZero() {
		t.Fatalf("Corrections = %+v, %v", list, err)
	}
	if list, err := c.CorrectionReports(ctx, "File", `/etc/"odd"`, since, []string{"n1", "n2"}); err != nil || len(list) != 1 || list[0].Report != "abc" {
		t.Fatalf("CorrectionReports = %+v, %v", list, err)
	}
	// Only events that succeeded: a no-op run's message says corrective too.
	marker := `status = "success" and (corrective_change = true or message ~ " \\(corrective\\)$")`
	for _, i := range []int{0, 2, 3} {
		if !strings.Contains(got[i], marker) {
			t.Errorf("query %d does not select corrections: %s", i, got[i])
		}
	}
	if strings.Contains(got[1], "corrective") || !strings.Contains(got[1], "latest_report? = true") {
		t.Errorf("NodesWithEvents asks %s", got[1])
	}
	if !strings.Contains(got[3], `resource_title = "/etc/\"odd\""`) || !strings.Contains(got[3], `certname in ["n1", "n2"]`) {
		t.Errorf("CorrectionReports asks %s", got[3])
	}
	if list, err := c.CorrectionReports(ctx, "File", "x", since, nil); err != nil || list != nil || len(got) != 4 {
		t.Errorf("no nodes should ask nothing: %v %v, %d queries", list, err, len(got))
	}
}

func TestFleetFactsNamed(t *testing.T) {
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Query string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = append(got, body.Query)
		if strings.HasPrefix(body.Query, "inventory") {
			_, _ = w.Write([]byte(`[{"certname":"n1"},{"certname":"n2"}]`))
			return
		}
		_, _ = w.Write([]byte(`[{"certname":"n1","name":"os","value":{"family":"Debian"}},{"certname":"gone","name":"os","value":{}}]`))
	}))
	defer server.Close()
	c := &Client{baseURL: server.URL, http: server.Client()}
	nodes, err := c.FleetFactsNamed(context.Background(), []string{"os", `o"dd`})
	if err != nil || len(nodes) != 2 {
		t.Fatalf("%v, %v", nodes, err)
	}
	// A node without the fact is still a node: a rule can match on that.
	if nodes[0].Facts["os"].(map[string]any)["family"] != "Debian" || nodes[1].Facts == nil || len(nodes[1].Facts) != 0 {
		t.Errorf("facts = %v", nodes)
	}
	if got[1] != `facts[certname, name, value] { name in ["os", "o\"dd"] }` {
		t.Errorf("asked %s", got[1])
	}
	if nodes, err := c.FleetFactsNamed(context.Background(), nil); err != nil || len(nodes) != 2 || len(got) != 3 {
		t.Errorf("no names = %v, %v, after %d queries", nodes, err, len(got))
	}
}
