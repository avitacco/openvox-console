package agentpackage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/agentupgrade"
	"github.com/voxpupuli/enterprise-console/internal/testdb"
)

// testStore returns a PgStore and a certname prefix unique to this
// test. The database is shared with a development console, so the
// target row is saved and put back afterwards.
func testStore(t *testing.T) (*PgStore, string) {
	t.Helper()
	pool := testdb.Pool(t)
	prefix := fmt.Sprintf("agentpackage-%s-%d.", t.Name(), time.Now().UnixNano())
	s := NewStore(pool)
	saved, err := s.Target(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM node_puppet_agents WHERE certname LIKE $1`, prefix+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM puppet_agent_target`)
		if saved != nil {
			_ = s.SetTarget(ctx, *saved)
		}
	})
	return s, prefix
}

func TestPgStore_Reports(t *testing.T) {
	s, prefix := testStore(t)
	ctx := context.Background()
	name := prefix + "web01"

	if r, err := s.Report(ctx, name); err != nil || r != nil {
		t.Fatalf("before any report: %+v, %v", r, err)
	}
	// A PE node after enrollment, then the same node after its swap.
	for _, want := range []Report{
		{Certname: name, Package: PuppetAgent, Version: "7.34.0", Collection: 7},
		{Certname: name, Package: OpenvoxAgent, Version: "8.24.1", Collection: 8},
	} {
		if err := s.RecordReport(ctx, want); err != nil {
			t.Fatal(err)
		}
		got, err := s.Report(ctx, name)
		if err != nil || got == nil {
			t.Fatalf("Report = %+v, %v", got, err)
		}
		if got.Package != want.Package || got.Version != want.Version || got.Collection != want.Collection || got.Reason != "" || got.ReportedAt.IsZero() {
			t.Errorf("stored %+v, want %+v", got, want)
		}
	}
	if err := s.RecordReport(ctx, Report{Certname: prefix + "old", Reason: ReasonClientTooOld}); err != nil {
		t.Fatal(err)
	}
	all, err := s.Reports(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, r := range all {
		if r.Certname == prefix+"old" && r.Package == "" && r.Reason == ReasonClientTooOld {
			found++
		}
		if r.Certname == name {
			found++
		}
	}
	if found != 2 {
		t.Errorf("Reports lists %d of the two nodes", found)
	}
}

func TestPgStore_Target(t *testing.T) {
	s, _ := testStore(t)
	ctx := context.Background()
	if _, err := s.pool.Exec(ctx, `DELETE FROM puppet_agent_target`); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Target(ctx); err != nil || got != nil {
		t.Fatalf("no target yet: %+v, %v", got, err)
	}
	if err := s.SetTarget(ctx, Target{Collection: 8, Version: "8.24.1", UpdatedBy: "admin"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTarget(ctx, Target{Collection: 7, UpdatedBy: "ops"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Target(ctx)
	if err != nil || got == nil || got.Collection != 7 || got.Version != "" || got.UpdatedBy != "ops" || got.Label() != "latest in collection 7" {
		t.Fatalf("Target = %+v, %v", got, err)
	}
	if err := s.SetTarget(ctx, Target{Collection: 8, Version: "7.37.2", UpdatedBy: "x"}); err == nil {
		t.Error("a version outside its collection was stored")
	}
}

func TestTargetValidate(t *testing.T) {
	for _, tc := range []struct {
		t  Target
		ok bool
	}{
		{Target{Collection: 8, Version: "8.24.1"}, true},
		{Target{Collection: 7}, true},
		{Target{Collection: 9}, false},
		{Target{Collection: 8, Version: "8.24"}, false},
		{Target{Collection: 8, Version: "v8.24.1"}, false},
		{Target{Collection: 8, Version: "7.37.2"}, false},
	} {
		if err := tc.t.Validate(); (err == nil) != tc.ok {
			t.Errorf("%+v: %v", tc.t, err)
		}
	}
}

func TestReportFromStatus(t *testing.T) {
	cases := []struct {
		name   string
		status *agentupgrade.Status
		want   Report
	}{
		{"cannot report its build", nil, Report{Certname: "n", Reason: ReasonClientTooOld}},
		{"reports no Puppet agent", &agentupgrade.Status{Digest: "d"}, Report{Certname: "n", Reason: ReasonClientTooOld}},
		{"puppet-agent", &agentupgrade.Status{PuppetAgent: &agentupgrade.PuppetAgent{Name: "puppet-agent", Version: "7.34.0", Collection: 7}},
			Report{Certname: "n", Package: PuppetAgent, Version: "7.34.0", Collection: 7}},
		{"not packaged", &agentupgrade.Status{PuppetAgent: &agentupgrade.PuppetAgent{Reason: "not installed by a package"}},
			Report{Certname: "n", Reason: "not installed by a package"}},
	}
	for _, tc := range cases {
		if got := ReportFromStatus("n", tc.status); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
