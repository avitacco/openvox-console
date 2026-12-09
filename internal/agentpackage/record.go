package agentpackage

import (
	"context"
	"log/slog"

	"github.com/voxpupuli/enterprise-console/internal/agentupgrade"
)

// ReportFromStatus is the report for what a node's client said on
// connect. A client that cannot report its build (nil), or reports no
// Puppet agent package, predates this change and is unknown until it is
// upgraded.
func ReportFromStatus(certname string, status *agentupgrade.Status) Report {
	if status == nil || status.PuppetAgent == nil {
		return Report{Certname: certname, Reason: ReasonClientTooOld}
	}
	p := status.PuppetAgent
	r := Report{Certname: certname, Reason: p.Reason}
	if p.Name == PuppetAgent || p.Name == OpenvoxAgent {
		r = Report{Certname: certname, Package: p.Name, Version: p.Version, Collection: p.Collection}
	} else if r.Reason == "" {
		r.Reason = "not installed by a package"
	}
	return r
}

// StatusRecorder is agentupgrade.Config.OnStatus: it records the
// Puppet agent package from every client status the console reads.
func StatusRecorder(store Store, logger *slog.Logger) func(ctx context.Context, certname string, status *agentupgrade.Status) {
	if logger == nil {
		logger = slog.Default()
	}
	return func(ctx context.Context, certname string, status *agentupgrade.Status) {
		if err := store.RecordReport(ctx, ReportFromStatus(certname, status)); err != nil {
			logger.Warn("could not record a node's Puppet agent package", "certname", certname, "error", err)
		}
	}
}
