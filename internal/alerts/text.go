package alerts

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// oneLine removes line breaks and other control characters. Names come
// from rules, packages and providers, and must not be able to add a mail
// header or fake a line.
func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)), " ")
}

func shorten(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit-1]) + "…"
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

var endReasons = map[string]string{
	EndFixed:       "fixed",
	EndNodeRemoved: "ended: the affected nodes were removed",
	EndNoMatch:     "ended: no longer matches the rule",
	EndRecovered:   "syncing again",
	EndDismissed:   "dismissed by an administrator, not confirmed as fixed",
}

// title says in one line what m is about.
func title(m Message) string {
	return oneLine(rawTitle(m))
}

func rawTitle(m Message) string {
	if m.Type == TypeTest {
		return "Test message from OpenVox Console"
	}
	if s := m.Summary; s != nil {
		n := count(s.Total, "alert", "alerts")
		vulns := count(s.Total, "vulnerability", "vulnerabilities")
		switch m.Type {
		case TypeSummary:
			verb := "match"
			if s.Total == 1 {
				verb = "matches"
			}
			return fmt.Sprintf("%s already %s the rule %q (%s)", vulns, verb, ruleName(m), bySeverity(s))
		case TypeManyStarted:
			return fmt.Sprintf("%s found (%s)", vulns, bySeverity(s))
		case TypeManyChanged:
			return "Severity raised for " + vulns
		case TypeManyUnconfirmed:
			return fmt.Sprintf("%s can no longer be confirmed", n)
		default:
			return n + " ended"
		}
	}
	a := m.Alert
	if a == nil {
		return "Message from OpenVox Console"
	}
	if a.Kind == KindProvider {
		name := ""
		if a.Provider != nil {
			name = a.Provider.Name
		}
		if m.Type == TypeEnded {
			if a.EndReason == EndRecovered {
				return fmt.Sprintf("Vulnerability provider %s is syncing again", name)
			}
			return fmt.Sprintf("Vulnerability provider %s is no longer checked", name)
		}
		return fmt.Sprintf("Vulnerability provider %s has stopped syncing", name)
	}
	switch m.Type {
	case TypeChanged:
		return fmt.Sprintf("%s is now %s (was %s) on %s", a.Vulnerability, a.Severity, a.PreviousSeverity, count(a.AffectedNodes, "node", "nodes"))
	case TypeUnconfirmed:
		return a.Vulnerability + " can no longer be confirmed: its nodes are not being assessed"
	case TypeEnded:
		return a.Vulnerability + " " + endReasons[a.EndReason]
	default:
		return fmt.Sprintf("%s (%s) on %s", a.Vulnerability, a.Severity, count(a.AffectedNodes, "node", "nodes"))
	}
}

func ruleName(m Message) string {
	if m.Rule == nil {
		return ""
	}
	return m.Rule.Name
}

func bySeverity(s *Summary) string {
	var parts []string
	for i := len(severities) - 1; i >= 0; i-- {
		if n := s.BySeverity[severities[i]]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, severities[i]))
		}
	}
	return strings.Join(parts, ", ")
}

// fact is one labelled line of a message.
type fact struct{ Label, Value string }

// facts is the detail below a title.
func facts(m Message) []fact {
	var out []fact
	add := func(label, value string) {
		if value = oneLine(value); value != "" {
			out = append(out, fact{label, value})
		}
	}
	if m.Type == TypeTest {
		add("Note", "This is a test. Nothing is wrong, and nothing needs to be done.")
	}
	if a := m.Alert; a != nil {
		if p := a.Provider; p != nil && m.Type != TypeEnded {
			last := "never"
			if p.LastSuccess != nil {
				last = p.LastSuccess.UTC().Format(time.RFC1123)
			}
			add("Last successful sync", last)
			add("Last error", shorten(p.LastError, 1000))
		}
		if a.Kind == KindVulnerability && m.Type != TypeEnded {
			add("Severity", a.Severity)
			if a.FixAvailable {
				add("Fix", "available")
			} else {
				add("Fix", "none known")
			}
			var packages []string
			for _, p := range a.Packages {
				if p.FixedVersion != "" {
					packages = append(packages, p.Name+" (fixed in "+p.FixedVersion+")")
				} else {
					packages = append(packages, p.Name)
				}
			}
			add("Packages", strings.Join(packages, ", "))
			label, total := "Nodes", a.AffectedNodes
			if m.Type == TypeUnconfirmed {
				label, total = "Nodes not assessed", len(a.Nodes)
			}
			nodes := strings.Join(a.Nodes, ", ")
			if more := total - len(a.Nodes); more > 0 && nodes != "" {
				nodes += fmt.Sprintf(" and %d more", more)
			}
			add(label, nodes)
		}
		if m.Type == TypeUnconfirmed {
			add("Note", "The console can no longer tell whether this is fixed. A provider was disabled, or the nodes no longer report what is installed.")
		}
	}
	if s := m.Summary; s != nil {
		if len(s.ByEndReason) > 0 {
			var parts []string
			for reason, n := range s.ByEndReason {
				parts = append(parts, fmt.Sprintf("%d %s", n, endReasons[reason]))
			}
			sort.Strings(parts)
			add("Why", strings.Join(parts, "; "))
		} else if m.Type != TypeManyUnconfirmed {
			add("With a fix available", fmt.Sprint(s.WithFix))
		}
		var top []string
		for _, a := range s.MostSevere {
			name := a.Vulnerability
			if a.Provider != nil {
				name = a.Provider.Name
			}
			top = append(top, name+" ("+a.Severity+")")
		}
		if more := s.Total - len(top); more > 0 {
			top = append(top, fmt.Sprintf("and %d more", more))
		}
		add("Most severe", strings.Join(top, ", "))
	}
	add("Rule", ruleName(m))
	return out
}
