package codemanager

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"time"
)

// accessCheckEnvironment is the environment the access check asks the
// Puppet servers to forget. It is reserved: no environment has this name,
// so a server that allows the request drops nothing.
const accessCheckEnvironment = "openvox_console_access_check"

const (
	// accessCheckInterval is how often access is checked while every
	// server allows it.
	accessCheckInterval = time.Hour
	// accessRecheckInterval is how often while one does not, so that a
	// fixed server is not reported as broken for an hour.
	accessRecheckInterval = 5 * time.Minute
)

// AccessStatus is the last check that every Puppet server lets the console
// make deployed code live.
type AccessStatus struct {
	// CheckedAt is nil until the first check has finished, and when there
	// is nothing to check because code deployment is not configured.
	CheckedAt *time.Time `json:"checkedAt,omitempty"`
	ActivationDetail
}

// OK reports whether deployed code would go live everywhere.
func (s AccessStatus) OK() bool { return s.Activation() == ActivationLive }

// accessState holds the last check. Its zero value is ready to use.
type accessState struct {
	mu   sync.Mutex
	last AccessStatus
	// logged is what the last check found, to log only changes.
	logged *ActivationDetail
	wake   chan struct{}
}

func (a *accessState) wakeups() chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.wake == nil {
		a.wake = make(chan struct{}, 1)
	}
	return a.wake
}

// note records what a deploy or a retry just found, which is as good as a
// check, and has the running check loop, if any, check now.
func (a *accessState) note(detail ActivationDetail) {
	now := time.Now().UTC()
	a.mu.Lock()
	a.last = AccessStatus{CheckedAt: &now, ActivationDetail: detail}
	a.mu.Unlock()
	select {
	case a.wakeups() <- struct{}{}:
	default: // one is already due
	}
}

func (a *accessState) get() AccessStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.last
}

// Access returns the last access check.
func (h *Handlers) Access() AccessStatus { return h.access.get() }

func (h *Handlers) getAccess(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.Access())
}

// RunAccessChecks checks access now, then regularly until ctx is done. It
// does nothing when code deployment is not configured: the console then
// has nothing to tell the servers about.
func (h *Handlers) RunAccessChecks(ctx context.Context) {
	if !h.deployer.Configured() {
		return
	}
	for {
		h.CheckAccess(ctx)
		interval := accessCheckInterval
		if !h.Access().OK() {
			interval = accessRecheckInterval
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-h.access.wakeups():
			timer.Stop()
		case <-timer.C:
		}
	}
}

// CheckAccess asks each Puppet server a deploy would be announced to, with
// the same request and credential, whether the console may make code live.
// It logs what it finds when that differs from the last check.
func (h *Handlers) CheckAccess(ctx context.Context) {
	detail := h.flushEnvironmentCache(ctx, accessCheckEnvironment)
	if ctx.Err() != nil {
		return // shutting down: the answers mean nothing
	}
	now := time.Now().UTC()

	h.access.mu.Lock()
	previous := h.access.logged
	h.access.logged = &detail
	h.access.last = AccessStatus{CheckedAt: &now, ActivationDetail: detail}
	h.access.mu.Unlock()

	if previous != nil && sameFindings(*previous, detail) {
		return
	}
	if detail.NotConfigured != "" {
		h.logger.Warn("code deployment is configured but no Puppet server is; deployed code will not go live until the Puppet servers restart",
			"setting", detail.NotConfigured)
		return
	}
	if detail.LookupError != "" {
		h.logger.Warn("could not look up which Puppet servers compile catalogs; only the configured server is told about deployed code",
			"error", detail.LookupError)
	}
	for _, s := range detail.Servers {
		switch s.Result {
		case ServerRefused:
			h.logger.Warn("a Puppet server does not let the console clear its environment cache; deployed code will not go live on it until it restarts",
				"server", s.Server, "error", s.Reason,
				"fix", "add a rule for the console's certificate to the server's auth.conf (see the install guide), or use the openvoxserver image of this console's release")
		case ServerUnreachable:
			h.logger.Warn("could not reach a Puppet server to check that deployed code can go live on it", "server", s.Server, "error", s.Reason)
		}
	}
	if detail.Activation() == ActivationLive {
		h.logger.Info("every Puppet server lets the console make deployed code live", "servers", len(detail.Servers))
	}
}

// sameFindings compares two checks without the wording of their errors,
// which can differ every time (a port number, say).
func sameFindings(a, b ActivationDetail) bool {
	return a.NotConfigured == b.NotConfigured && (a.LookupError == "") == (b.LookupError == "") &&
		slices.EqualFunc(a.Servers, b.Servers, func(x, y ServerResult) bool {
			return x.Server == y.Server && x.Result == y.Result
		})
}
