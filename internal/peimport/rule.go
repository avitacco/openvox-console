package peimport

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/voxpupuli/enterprise-console/internal/classifier"
)

// convertRule turns a PE rule into pins and a console rule matching the
// same nodes. A node named by an "or" at the top is how PE writes a pin.
// The pins are right even when err says the rest cannot be converted.
func convertRule(rule any) (pins []string, converted *classifier.Rule, err error) {
	if rule == nil {
		return nil, nil, nil
	}
	if name, ok := pinned(rule); ok {
		return []string{name}, nil, nil
	}
	parts, ok := rule.([]any)
	if !ok || len(parts) < 2 || parts[0] != "or" {
		r, err := convertCondition(rule)
		if err != nil {
			return nil, nil, err
		}
		return nil, &r, nil
	}
	var rest []classifier.Rule
	seen := map[string]bool{}
	for _, part := range parts[1:] {
		if name, ok := pinned(part); ok {
			if !seen[name] {
				seen[name] = true
				pins = append(pins, name)
			}
			continue
		}
		r, partErr := convertCondition(part)
		if partErr != nil && err == nil {
			err = partErr
		}
		rest = append(rest, r)
	}
	switch {
	case err != nil:
		return pins, nil, err
	case len(rest) == 0:
		return pins, nil, nil
	case len(rest) == 1:
		return pins, &rest[0], nil
	}
	return pins, &classifier.Rule{Any: rest}, nil
}

// pinned reports the node that ["=", "name", certname] names.
func pinned(rule any) (string, bool) {
	parts, ok := rule.([]any)
	if !ok || len(parts) != 3 || parts[0] != "=" || parts[1] != "name" {
		return "", false
	}
	name, ok := parts[2].(string)
	return name, ok && name != ""
}

func convertCondition(rule any) (classifier.Rule, error) {
	var none classifier.Rule
	parts, ok := rule.([]any)
	if !ok || len(parts) == 0 {
		return none, errors.New("part of it is not a condition")
	}
	operator, _ := parts[0].(string)
	switch operator {
	case "and", "or":
		if len(parts) == 1 {
			return none, fmt.Errorf("it has an %q without conditions", operator)
		}
		inner := make([]classifier.Rule, len(parts)-1)
		for i, part := range parts[1:] {
			r, err := convertCondition(part)
			if err != nil {
				return none, err
			}
			inner[i] = r
		}
		if operator == "and" {
			return classifier.Rule{All: inner}, nil
		}
		return classifier.Rule{Any: inner}, nil
	case "not":
		if len(parts) != 2 {
			return none, errors.New(`it has a "not" that does not hold exactly one condition`)
		}
		r, err := convertCondition(parts[1])
		if err != nil {
			return none, err
		}
		return classifier.Rule{Not: &r}, nil
	case "=", "~", ">", ">=", "<", "<=":
	case "<:":
		return none, errors.New(`it uses "<:" (array contains), which the console does not have`)
	default:
		return none, errors.New("it uses an operator the console does not know")
	}
	if len(parts) != 3 {
		return none, fmt.Errorf("it has a %q that is not a fact, an operator and a value", operator)
	}
	path, err := convertPath(parts[1])
	if err != nil {
		return none, err
	}
	var value string
	switch v := parts[2].(type) {
	case string:
		value = v
	case json.Number:
		value = v.String()
	case bool:
		value = strconv.FormatBool(v)
	default:
		return none, fmt.Errorf("it compares %s with something that is not text or a number", strings.Join(path, "."))
	}
	if operator == "~" {
		if err := checkPattern(value); err != nil {
			return none, err
		}
	}
	c := classifier.Rule{Operator: operator, Value: &value}
	c.FactPath, c.Path = strings.Join(path, "."), nil
	for _, part := range path {
		if strings.ContainsAny(part, `."\`) || strings.TrimSpace(part) != part {
			c.FactPath, c.Path = "", path
		}
	}
	return c, nil
}

func convertPath(path any) ([]string, error) {
	if path == "name" {
		return []string{"trusted", "certname"}, nil
	}
	if field, ok := path.(string); ok {
		return nil, fmt.Errorf("it uses the node property %q, which the console does not know", field)
	}
	parts, ok := path.([]any)
	if !ok || len(parts) < 2 || (parts[0] != "fact" && parts[0] != "trusted") {
		return nil, errors.New("it names a fact in a way the console does not know")
	}
	var out []string
	if parts[0] == "trusted" {
		out = append(out, "trusted")
	} else if parts[1] == "trusted" {
		return nil, errors.New(`it uses a fact named "trusted", which the console takes for the node's certificate`)
	}
	for _, part := range parts[1:] {
		switch p := part.(type) {
		case string:
			if p == "" {
				return nil, errors.New("it has a fact path with an empty part")
			}
			out = append(out, p)
		case json.Number:
			return nil, fmt.Errorf("it takes item %s of the array %s, which the console cannot do", p, strings.Join(out, "."))
		default:
			return nil, errors.New("it names a fact in a way the console does not know")
		}
	}
	return out, nil
}

// checkPattern refuses a Java regular expression that Go cannot compile,
// or would compile to something that matches other text.
func checkPattern(pattern string) error {
	bad := func(why string) error {
		return fmt.Errorf("its regular expression %q %s", pattern, why)
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return bad("uses something the console does not support, such as a lookahead or a backreference")
	}
	inClass := false
	for i := 0; i < len(pattern); i++ {
		rest := pattern[i:]
		switch {
		case strings.HasPrefix(rest, `\Q`):
			end := strings.Index(rest, `\E`)
			if end < 0 {
				return nil
			}
			i += end + 1
		case rest[0] == '\\':
			if len(rest) > 1 && rest[1] == 'v' {
				return bad(`uses \v, which matches less here than in Puppet Enterprise`)
			}
			i++
		case inClass && (rest[0] == '[' || strings.HasPrefix(rest, "&&")):
			return bad("combines character classes, which means something else here than in Puppet Enterprise")
		case inClass:
			inClass = rest[0] != ']'
		case rest[0] == '[':
			inClass = true
			if strings.HasPrefix(rest, "[]") || strings.HasPrefix(rest, "[^]") {
				return bad("has a character class starting with ], which means something else here than in Puppet Enterprise")
			}
		case strings.HasPrefix(rest, "(?"):
			flags := rest[2:]
			if end := strings.IndexAny(flags, ":)<P="); end >= 0 && strings.Contains(flags[:end], "U") {
				return bad("uses the flag U, which means something else here than in Puppet Enterprise")
			}
		}
	}
	return nil
}
