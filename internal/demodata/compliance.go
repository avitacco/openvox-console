package demodata

import "hash/fnv"

// ComplianceDays is how many days of compliance history the demo has.
const ComplianceDays = 120

// ComplianceGap is a day, counted back from today, on which nothing was
// recorded, so that the trend has a gap in it.
const ComplianceGap = 41

// ComplianceState is what the demo node was on the day daysAgo days ago,
// in internal/compliance's words. Today's follows from the fleet's last
// runs. Before that a node had more trouble the longer ago it was, so the
// trend improves, as it does for a fleet somebody looks after; the
// "random" days are fixed by the node's name, so every run gives the same.
func ComplianceState(n Node, daysAgo int) string {
	if daysAgo == 0 {
		switch {
		case n.ReportAge.Hours() > 24:
			return "not_reporting"
		case n.Status == StatusFailed:
			return "failed"
		case n.CorrectiveChange:
			return "corrected"
		}
		return "compliant"
	}
	h := fnv.New32a()
	// Trouble lasts a few days, not one: the same draw covers three.
	_, _ = h.Write([]byte(n.Certname + string(rune('a'+daysAgo/3))))
	draw := int(h.Sum32() % 1000)
	trouble := 60 + daysAgo*2
	switch {
	case draw < trouble/2:
		return "failed"
	case draw < trouble*3/4:
		return "pending"
	case draw < trouble:
		return "not_reporting"
	case draw < trouble+50:
		return "corrected"
	}
	return "compliant"
}
