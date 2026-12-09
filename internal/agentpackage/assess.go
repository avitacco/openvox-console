package agentpackage

import "sort"

// A node's state against the target.
const (
	// StatePuppetAgent runs Puppet's puppet-agent.
	StatePuppetAgent = "puppet-agent"
	// StateOther runs an openvox-agent other than the target, or any
	// openvox-agent when no target is set.
	StateOther = "other"
	// StateCurrent runs the target (or, for a "latest" target, any
	// openvox-agent in its collection).
	StateCurrent = "current"
	// StateUnknown has not reported a package.
	StateUnknown = "unknown"
)

// ReasonNeverReported is an unknown node's reason when no agent client
// of this console's has reported for it.
const ReasonNeverReported = "no agent client has reported for this node"

// NodeState is one node assessed against the target.
type NodeState struct {
	Certname   string `json:"certname"`
	State      string `json:"state"`
	Package    string `json:"package,omitempty"`
	Version    string `json:"version,omitempty"`
	Collection int    `json:"collection,omitempty"`
	Reason     string `json:"reason,omitempty"`
	// Newer is an openvox-agent later than an exact target: a run leaves
	// it alone rather than downgrade it.
	Newer bool `json:"newer,omitempty"`
	// CollectionChange is a node an upgrade would move to another
	// release collection, such as 7 to 8.
	CollectionChange bool `json:"collectionChange,omitempty"`
}

// Assess places one node against the target. r is nil for a node that
// has never reported; t is nil when no target is set.
func Assess(certname string, r *Report, t *Target) NodeState {
	if r == nil {
		return NodeState{Certname: certname, State: StateUnknown, Reason: ReasonNeverReported}
	}
	n := NodeState{Certname: certname, Package: r.Package, Version: r.Version, Collection: r.Collection, Reason: r.Reason}
	switch r.Package {
	case PuppetAgent:
		n.State = StatePuppetAgent
	case OpenvoxAgent:
		n.State = StateOther
		if t != nil && Matches(*r, *t) {
			n.State = StateCurrent
		}
		if t != nil && t.Version != "" && compareVersions(r.Version, t.Version) > 0 {
			n.Newer = true
		}
	default:
		n.State = StateUnknown
		return n
	}
	if t != nil && n.State != StateCurrent && !n.Newer && r.Collection != t.Collection {
		n.CollectionChange = true
	}
	return n
}

// Matches reports whether r is the target: openvox-agent at the exact
// version, or in the collection of a "latest" target.
func Matches(r Report, t Target) bool {
	if r.Package != OpenvoxAgent {
		return false
	}
	if t.Version != "" {
		return r.Version == t.Version
	}
	return r.Collection == t.Collection
}

// FleetStatus is the fleet in the caller's scope against the target.
type FleetStatus struct {
	Target *Target        `json:"target"`
	Counts map[string]int `json:"counts"`
	Nodes  []NodeState    `json:"nodes"`
}

// AssessFleet assesses every node in certnames.
func AssessFleet(certnames []string, reports map[string]*Report, t *Target) FleetStatus {
	sorted := append([]string(nil), certnames...)
	sort.Strings(sorted)
	fs := FleetStatus{Target: t, Nodes: make([]NodeState, 0, len(sorted)),
		Counts: map[string]int{StatePuppetAgent: 0, StateOther: 0, StateCurrent: 0, StateUnknown: 0}}
	for _, c := range sorted {
		n := Assess(c, reports[c], t)
		fs.Counts[n.State]++
		fs.Nodes = append(fs.Nodes, n)
	}
	return fs
}

// compareVersions compares dotted numeric versions.
func compareVersions(a, b string) int {
	as, bs := splitVersion(a), splitVersion(b)
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x = as[i]
		}
		if i < len(bs) {
			y = bs[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func splitVersion(v string) []int {
	var out []int
	n, digits := 0, false
	for i := 0; i <= len(v); i++ {
		if i < len(v) && v[i] >= '0' && v[i] <= '9' {
			n, digits = n*10+int(v[i]-'0'), true
			continue
		}
		if i == len(v) || v[i] == '.' {
			if digits {
				out = append(out, n)
			} else {
				out = append(out, 0)
			}
			n, digits = 0, false
			continue
		}
		// Anything else ends the numeric part.
		if digits {
			out = append(out, n)
		}
		return out
	}
	return out
}
