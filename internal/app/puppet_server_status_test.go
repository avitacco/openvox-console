package app

import (
	"context"
	"strings"
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/codemanager"
	"github.com/voxpupuli/enterprise-console/internal/stackstatus"
)

func TestPuppetServerDependencies(t *testing.T) {
	const primary = "https://openvoxserver:8140"
	access := codemanager.AccessStatus{ActivationDetail: codemanager.ActivationDetail{Servers: []codemanager.ServerResult{
		{Server: primary, URL: primary, Result: codemanager.ServerAccepted},
		{Server: "compile1", URL: "https://compile1:8140", Result: codemanager.ServerRefused, Reason: "not allowed"},
		{Server: "compile2", URL: "https://compile2:8140", Result: codemanager.ServerUnreachable, Reason: "no route to host"},
	}}}

	// A trailing slash in the setting must not make the primary look
	// like another server.
	got := puppetServerDependencies(primary+"/", access)
	want := []stackstatus.Dependency{
		{Name: "puppet-server", Target: primary, Health: stackstatus.HealthOK},
		{Name: "puppet-server compile1", Target: "https://compile1:8140", Health: stackstatus.HealthDegraded},
		{Name: "puppet-server compile2", Target: "https://compile2:8140", Health: stackstatus.HealthUnreachable},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if got[i].Name != w.Name || got[i].Target != w.Target || got[i].Health != w.Health {
			t.Errorf("dependency %d = %+v, want %+v", i, got[i], w)
		}
	}
	if !strings.Contains(got[1].Detail, "will not go live") || !strings.Contains(got[1].Detail, "not allowed") {
		t.Errorf("detail = %q, want what is missing and why", got[1].Detail)
	}

	none := puppetServerDependencies("", codemanager.AccessStatus{})
	if len(none) != 1 || none[0].Health != stackstatus.HealthNotConfigured {
		t.Errorf("with no server configured: %+v", none)
	}

	report := func(deps []stackstatus.Dependency) stackstatus.Instance {
		return stackstatus.NewReporter(stackstatus.Config{Extra: func() []stackstatus.Dependency { return deps }}).Report(context.Background())
	}
	if inst := report(got); len(inst.Dependencies) != 3 || inst.Health != stackstatus.HealthDegraded {
		t.Errorf("instance = %+v, want its Puppet servers and degraded", inst)
	}
	if inst := report(none); inst.Health != stackstatus.HealthOK {
		t.Errorf("an unconfigured server made the instance %s", inst.Health)
	}
}
