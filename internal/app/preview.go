package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
	"github.com/voxpupuli/enterprise-console/internal/rbac"
)

// previewFacts reads a node's facts for a change preview, trusted facts
// among them as openvoxdb keeps them.
func previewFacts(client *openvoxdb.Client) func(ctx context.Context, certname string) (map[string]any, error) {
	return func(ctx context.Context, certname string) (map[string]any, error) {
		facts, err := client.Facts(ctx, certname)
		if err != nil {
			return nil, err
		}
		out := make(map[string]any, len(facts))
		for _, f := range facts {
			var value any
			dec := json.NewDecoder(bytes.NewReader(f.Value))
			// Sent on as they came: 2.0 is not 2 to Puppet.
			dec.UseNumber()
			if err := dec.Decode(&value); err != nil {
				return nil, fmt.Errorf("decode fact %q: %w", f.Name, err)
			}
			out[f.Name] = value
		}
		return out, nil
	}
}

// readableNodes is the nodes a caller may read, whatever permission their
// request was let in by.
func readableNodes(nodeScope nodescope.Func) func(r *http.Request) (nodescope.Scope, bool, error) {
	const permission = "nodes:read"
	read := scopeFor(nodeScope, permission)
	return func(r *http.Request) (nodescope.Scope, bool, error) {
		claims, ok := rbac.ClaimsFromContext(r.Context())
		if !ok || !claims.HasPermission(permission) {
			return nodescope.Scope{}, false, nil
		}
		scope, err := read(r)
		return scope, true, err
	}
}
