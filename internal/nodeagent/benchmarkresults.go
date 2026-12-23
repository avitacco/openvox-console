package nodeagent

import (
	"encoding/xml"
	"errors"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// maxRuleText bounds one text of a rule. The longest seen is 2.5 KB.
const maxRuleText = 16 << 10

// parsedBenchmark is what is kept of an XCCDF results file.
type parsedBenchmark struct {
	version  string
	outcomes map[string]string
	score    *float64
	rules    []benchmarkRule
}

// outcomeWeight orders outcomes by how much they say is wrong, for a rule
// evaluated several times: it is as good as its worst.
var outcomeWeight = map[string]int{
	"fail": 8, "error": 7, "unknown": 6, "notchecked": 5, "informational": 4, "fixed": 3, "pass": 2, "notapplicable": 1,
}

// xmlText is an element holding text and markup.
type xmlText struct {
	Inner string `xml:",innerxml"`
}

type xmlRule struct {
	ID          string    `xml:"id,attr"`
	Severity    string    `xml:"severity,attr"`
	Title       []xmlText `xml:"title"`
	Description []xmlText `xml:"description"`
	Rationale   []xmlText `xml:"rationale"`
}

type xmlTestResult struct {
	SetValues []struct {
		ID    string `xml:"idref,attr"`
		Value string `xml:",chardata"`
	} `xml:"set-value"`
	Results []struct {
		ID     string `xml:"idref,attr"`
		Result string `xml:"result"`
	} `xml:"rule-result"`
	Scores []struct {
		System string `xml:"system,attr"`
		Value  string `xml:",chardata"`
	} `xml:"score"`
}

// parseBenchmarkResults reduces the results file, which is tens of
// megabytes, to what the console is sent. It is read twice, a piece at a
// time: the rules come before the test's results, and what they say
// depends on the values and the selection given there.
func parseBenchmarkResults(file string) (*parsedBenchmark, error) {
	out := &parsedBenchmark{outcomes: map[string]string{}}
	var test *xmlTestResult
	err := eachElement(file, func(d *xml.Decoder, start xml.StartElement, depth int) (bool, error) {
		switch {
		case depth == 2 && start.Name.Local == "version":
			var v string
			if err := d.DecodeElement(&v, &start); err != nil {
				return false, err
			}
			out.version = strings.TrimSpace(v)
			return true, nil
		case start.Name.Local == "TestResult":
			test = &xmlTestResult{}
			return true, d.DecodeElement(test, &start)
		case start.Name.Local == "Rule", start.Name.Local == "Value", start.Name.Local == "Profile":
			return true, d.Skip()
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	if test == nil {
		return nil, errors.New("no test result in it")
	}
	for _, r := range test.Results {
		outcome := strings.TrimSpace(r.Result)
		if outcome == "" || outcome == "notselected" {
			continue
		}
		id := strings.TrimPrefix(r.ID, benchmarkRulePrefix)
		if had, ok := out.outcomes[id]; !ok || outcomeWeight[outcome] > outcomeWeight[had] {
			out.outcomes[id] = outcome
		}
	}
	if len(out.outcomes) == 0 {
		return nil, errors.New("the scan evaluated no rules")
	}
	for _, s := range test.Scores {
		if v, err := strconv.ParseFloat(strings.TrimSpace(s.Value), 64); err == nil && strings.HasSuffix(s.System, ":default") {
			out.score = &v
		}
	}
	values := map[string]string{}
	for _, v := range test.SetValues {
		values[v.ID] = strings.TrimSpace(v.Value)
	}

	err = eachElement(file, func(d *xml.Decoder, start xml.StartElement, _ int) (bool, error) {
		switch start.Name.Local {
		case "TestResult", "Profile", "Value":
			return true, d.Skip()
		case "Rule":
			var r xmlRule
			if err := d.DecodeElement(&r, &start); err != nil {
				return true, err
			}
			id := strings.TrimPrefix(r.ID, benchmarkRulePrefix)
			if _, ok := out.outcomes[id]; !ok {
				return true, nil
			}
			severity := r.Severity
			switch severity {
			case "low", "medium", "high", "info":
			default:
				severity = "unknown"
			}
			out.rules = append(out.rules, benchmarkRule{
				ID: id, Severity: severity, Title: plainText(r.Title, values),
				Description: plainText(r.Description, values), Rationale: plainText(r.Rationale, values),
			})
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out.rules, func(i, j int) bool { return out.rules[i].ID < out.rules[j].ID })
	return out, nil
}

// eachElement reads file and gives visit every element's start, with how
// deep it is. visit says whether it has read the element to its end.
func eachElement(file string, visit func(d *xml.Decoder, start xml.StartElement, depth int) (consumed bool, err error)) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	d := xml.NewDecoder(f)
	depth := 0
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			consumed, err := visit(d, t, depth+1)
			if err != nil {
				return err
			}
			if !consumed {
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
}

// plainText is the first of a rule's texts without its markup: line breaks
// and list items stay, values the profile sets are filled in.
func plainText(texts []xmlText, values map[string]string) string {
	if len(texts) == 0 {
		return ""
	}
	d := xml.NewDecoder(strings.NewReader("<t>" + texts[0].Inner + "</t>"))
	// The markup was well formed in the file; only its namespace prefixes
	// have lost their declarations.
	d.Strict = false
	var b strings.Builder
	pre := 0
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "br":
				b.WriteString("\n")
			case "p", "ul", "ol", "table", "tr":
				b.WriteString("\n")
			case "li":
				b.WriteString("\n- ")
			case "pre":
				b.WriteString("\n")
				pre++
			case "sub":
				for _, a := range t.Attr {
					if a.Name.Local == "idref" {
						b.WriteString(values[a.Value])
					}
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p", "ul", "ol", "table":
				b.WriteString("\n")
			case "pre":
				b.WriteString("\n")
				pre--
			}
		case xml.CharData:
			if pre > 0 {
				b.Write(t)
				continue
			}
			s := string(t)
			fields := strings.Join(strings.Fields(s), " ")
			if fields == "" {
				if s != "" {
					b.WriteString(" ")
				}
				continue
			}
			if strings.TrimLeft(s, " \t\r\n") != s {
				fields = " " + fields
			}
			if strings.TrimRight(s, " \t\r\n") != s {
				fields += " "
			}
			b.WriteString(fields)
		}
	}
	lines := strings.Split(b.String(), "\n")
	kept := lines[:0]
	for _, l := range lines {
		l = strings.TrimRight(strings.TrimPrefix(l, " "), " \t\r")
		if l == "" && (len(kept) == 0 || kept[len(kept)-1] == "") {
			continue
		}
		kept = append(kept, l)
	}
	text := strings.TrimSpace(strings.Join(kept, "\n"))
	if len(text) > maxRuleText {
		text = strings.ToValidUTF8(text[:maxRuleText], "") + "..."
	}
	return text
}
