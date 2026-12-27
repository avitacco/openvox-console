package codemanager

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// EnvironmentCacheFlush makes every Puppet server that may hold a cached
// copy of an environment reload it after a deploy. With
// environment_timeout = unlimited a server otherwise keeps compiling the
// code it loaded before the deploy until it restarts.
//
// The servers are the one the console is configured with (Primary) plus
// every server openvoxdb says compiled a catalog recently (Servers). A
// server that has compiled nothing within that window has either never
// loaded the environment or is not serving nodes, so missing it does no
// harm worth a manual server list.
type EnvironmentCacheFlush struct {
	// Primary is CONSOLE_PUPPET_SERVER_URL. Always flushed.
	Primary string
	// Servers returns the certnames of the servers that compiled recent
	// catalogs. Nil flushes Primary only.
	Servers func(ctx context.Context) ([]string, error)
	// Addresses maps a certname to the URL it is reached at, for a
	// server not reachable at https://<certname>:8140.
	Addresses map[string]string
	// Flush drops environment from the cache of the server at baseURL. An
	// error for a server that answered but does not allow it is marked
	// with Refused.
	Flush func(ctx context.Context, baseURL, environment string) error
}

// SetEnvironmentCacheFlush wires the post-deploy flush. Without it no
// server is told about new code.
func (h *Handlers) SetEnvironmentCacheFlush(f *EnvironmentCacheFlush) { h.cacheFlush = f }

const (
	// environmentCacheFlushTimeout bounds each server's flush, so a
	// server that does not answer cannot hold the deploy (and its lease)
	// open. The flushes run in parallel, so this is also the total.
	environmentCacheFlushTimeout = 30 * time.Second
	// serverDiscoveryTimeout bounds the openvoxdb lookup.
	serverDiscoveryTimeout = 10 * time.Second
	// defaultPuppetServerPort is where a discovered server is reached
	// when Addresses does not name it.
	defaultPuppetServerPort = "8140"
)

// flushTarget is one server to flush: its URL, and a name for messages.
type flushTarget struct {
	name, url string
}

// targets returns the servers to flush, Primary first, each server
// once. A discovered server whose address is Primary's is not repeated.
// The error reports a failed discovery; Primary is returned regardless.
func (f *EnvironmentCacheFlush) targets(ctx context.Context) ([]flushTarget, error) {
	var out []flushTarget
	seen := map[string]bool{}
	add := func(name, u string) {
		key := hostKey(u)
		if u == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, flushTarget{name: name, url: strings.TrimRight(u, "/")})
	}
	add(f.Primary, f.Primary)
	if f.Servers == nil {
		return out, nil
	}
	ctx, cancel := context.WithTimeout(ctx, serverDiscoveryTimeout)
	defer cancel()
	certnames, err := f.Servers(ctx)
	if err != nil {
		return out, err
	}
	sort.Strings(certnames)
	for _, certname := range certnames {
		if u, ok := f.Addresses[certname]; ok {
			add(certname, u)
			continue
		}
		add(certname, "https://"+net.JoinHostPort(certname, defaultPuppetServerPort))
	}
	return out, nil
}

// hostKey reduces a server URL to lower-case host:port, so the same
// server named twice - once configured, once discovered - is flushed
// once.
func hostKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return strings.ToLower(raw)
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	return strings.ToLower(net.JoinHostPort(u.Hostname(), port))
}

// refusedError is a Flush error that means the server answered and does
// not allow the console to clear its cache, as opposed to one that could
// not be asked. The fix is different: a rule in its auth.conf.
type refusedError struct{ error }

func (e refusedError) Unwrap() error { return e.error }

// Refused marks err as a server's refusal, for Flush to return.
func Refused(err error) error { return refusedError{err} }

// Activation values: whether a successful deploy's code is live. A deploy
// for which that is not known has neither.
const (
	ActivationLive    = "live"
	ActivationNotLive = "not_live"
	// ActivationUnknown is only a filter value, never stored: it selects
	// successful deploys with no activation recorded.
	ActivationUnknown = "unknown"
)

// ServerResult values: how one Puppet server answered.
const (
	ServerAccepted    = "accepted"
	ServerRefused     = "refused"
	ServerUnreachable = "unreachable"
)

// ServerResult is one Puppet server's answer to being told to load an
// environment's code again.
type ServerResult struct {
	Server string `json:"server"`
	// URL is where it was asked.
	URL    string `json:"url"`
	Result string `json:"result"`
	Reason string `json:"reason,omitempty"`
}

// ActivationDetail is what happened when the Puppet servers were told.
type ActivationDetail struct {
	Servers []ServerResult `json:"servers,omitempty"`
	// LookupError is why the compile servers could not be looked up, so
	// that only the configured server is in Servers.
	LookupError string `json:"lookupError,omitempty"`
	// NotConfigured names the setting without which no server is told.
	NotConfigured string `json:"notConfigured,omitempty"`
}

// puppetServerSetting is what NotConfigured names.
const puppetServerSetting = "CONSOLE_PUPPET_SERVER_URL"

// Activation reduces the detail to a deploy's live state: live only when
// every server is known and accepted, and "" (unknown) when there was no
// server to ask.
func (d ActivationDetail) Activation() string {
	if d.NotConfigured != "" {
		return ""
	}
	if d.LookupError != "" || len(d.Servers) == 0 {
		return ActivationNotLive
	}
	for _, s := range d.Servers {
		if s.Result != ServerAccepted {
			return ActivationNotLive
		}
	}
	return ActivationLive
}

// problems describes everything that kept code from going live, one
// message per cause.
func (d ActivationDetail) problems() []string {
	var out []string
	if d.LookupError != "" {
		out = append(out, "could not look up which Puppet servers to tell about it, so only the configured server was told: "+d.LookupError)
	}
	for _, s := range d.Servers {
		if s.Result != ServerAccepted {
			out = append(out, fmt.Sprintf("Puppet server %s was not told to reload it: %s", s.Server, s.Reason))
		}
	}
	return out
}

// flushEnvironmentCache asks every Puppet server, in parallel, to load
// environment's code again, and reports how each answered. A server that
// does not keeps compiling the previous code until it is asked
// successfully or restarted.
func (h *Handlers) flushEnvironmentCache(ctx context.Context, environment string) ActivationDetail {
	if h.cacheFlush == nil || h.cacheFlush.Flush == nil || h.cacheFlush.Primary == "" {
		return ActivationDetail{NotConfigured: puppetServerSetting}
	}
	var detail ActivationDetail
	targets, err := h.cacheFlush.targets(ctx)
	if err != nil {
		detail.LookupError = err.Error()
	}

	detail.Servers = make([]ServerResult, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(ctx, environmentCacheFlushTimeout)
			defer cancel()
			result := ServerResult{Server: t.name, URL: t.url, Result: ServerAccepted}
			if err := h.cacheFlush.Flush(ctx, t.url, environment); err != nil {
				result.Result = ServerUnreachable
				var refused refusedError
				if errors.As(err, &refused) {
					result.Result = ServerRefused
				}
				result.Reason = err.Error()
			}
			detail.Servers[i] = result
		}()
	}
	wg.Wait()
	return detail
}
