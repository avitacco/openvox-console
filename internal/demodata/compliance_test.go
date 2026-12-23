package demodata_test

import (
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/compliance"
	"github.com/voxpupuli/enterprise-console/internal/demodata"
)

func TestComplianceHistoryIsPlausible(t *testing.T) {
	share := func(daysAgo int) float64 {
		matching := 0
		for _, n := range demodata.Fleet {
			state, ok := compliance.ParseState(demodata.ComplianceState(n, daysAgo))
			if !ok {
				t.Fatalf("%s, %d days ago: not a state", n.Certname, daysAgo)
			}
			if state.Matches() {
				matching++
			}
		}
		return float64(matching) / float64(len(demodata.Fleet))
	}
	month := func(from int) float64 {
		sum := 0.0
		for d := from; d < from+30; d++ {
			s := share(d)
			if s < 0.4 {
				t.Errorf("%d days ago only %.0f%% matched", d, 100*s)
			}
			sum += s
		}
		return sum / 30
	}
	first, last := month(demodata.ComplianceDays-30), month(1)
	if last <= first || last < 0.8 || last == 1 {
		t.Errorf("the first month averages %.0f%% and the last %.0f%%, want it to improve", 100*first, 100*last)
	}
	if s := share(0); s < 0.7 || s == 1 {
		t.Errorf("today %.0f%% match", 100*s)
	}
}
