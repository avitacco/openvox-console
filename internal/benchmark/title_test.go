package benchmark

import (
	"slices"
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
)

func TestTitle_IsOfTheNodesConcerned(t *testing.T) {
	t.Parallel()
	state := func(title string) NodeState {
		return NodeState{Profiles: []orchestrator.BenchmarkProfile{{Name: "cis", Title: title}}}
	}
	snap := &snapshot{
		inFleet: map[string]bool{"d1": true, "d2": true, "u1": true, "unknown": true},
		states:  map[string]NodeState{"d1": state("Debian"), "d2": state("Debian"), "u1": state("Ubuntu"), "hidden": state("Secret")},
	}
	for _, tc := range []struct {
		names []string
		want  titled
	}{
		{[]string{"d1", "d2", "unknown"}, titled{Title: "Debian"}},
		{[]string{"u1", "hidden"}, titled{Title: "Ubuntu"}},
		{[]string{"u1", "d1", "d2"}, titled{Titles: []string{"Debian", "Ubuntu"}}},
		{[]string{"hidden", "unknown"}, titled{}},
	} {
		if got := snap.title("cis", tc.names); got.Title != tc.want.Title || !slices.Equal(got.Titles, tc.want.Titles) {
			t.Errorf("%v: %+v, want %+v", tc.names, got, tc.want)
		}
	}
}
