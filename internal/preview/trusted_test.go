package preview

import (
	"reflect"
	"testing"
)

func TestTrustedFacts_AlwaysNameTheNode(t *testing.T) {
	stored := map[string]any{"certname": "n1", "authenticated": "remote", "extensions": map[string]any{"pp_role": "web"}}
	if got := trustedFacts("n1", map[string]any{"trusted": stored}); !reflect.DeepEqual(got, stored) {
		t.Errorf("an agent's trusted facts were changed: %v", got)
	}
	for name, facts := range map[string]map[string]any{
		"none stored":           {"os": "x"},
		"stored without a name": {"trusted": map[string]any{"certname": nil, "authenticated": "local"}},
	} {
		if got := trustedFacts("n1", facts); got["certname"] != "n1" || got["authenticated"] != "remote" {
			t.Errorf("%s: %v", name, got)
		}
	}
}
