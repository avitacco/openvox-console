package preview

import (
	"regexp"
	"sort"
	"strings"

	"github.com/voxpupuli/enterprise-console/internal/taskcatalog"
)

// hiddenText stands where a secret was.
const hiddenText = "[hidden]"

// secretWords make a parameter, a key or a setting a secret by its name.
// Older modules do not mark their passwords sensitive.
const secretWords = `passw(?:or)?d|passwd|passphrase|passcode|secret|token|private[_-]?key|api[_-]?key|access[_-]?key|auth[_-]?key|encryption[_-]?key|shared[_-]?key|credential|community[_-]?string`

var (
	secretName = regexp.MustCompile(`(?i)` + secretWords)
	// secretSetting is a setting in a text: password = x, "token": "x",
	// password x. secretAssignment needs the = or : and is for prose, in
	// which "password must be" is not a setting.
	secretSetting    = regexp.MustCompile(`(?i)((?:` + secretWords + `)[\w.-]*["']?(?:\s*(?:=>|[:=])\s*|\s+))\S.*`)
	secretAssignment = regexp.MustCompile(`(?i)((?:` + secretWords + `)[\w.-]*["']?\s*(?:=>|[:=])\s*)\S.*`)
	urlLogin         = regexp.MustCompile(`(://[^/\s:@]*:)[^/\s@]+@`)
	privateKey       = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|\z)`)
)

// minSecret is the shortest secret looked for elsewhere: anything shorter
// is found in every text.
const minSecret = 4

// redactor hides the secrets of one node's catalogs. It knows the values
// of every parameter that is a secret, so that a password is also hidden
// in the title, the file content or the command it was put into.
type redactor struct {
	known *strings.Replacer
}

func newRedactor(catalogs ...*taskcatalog.Catalog) *redactor {
	found := map[string]bool{}
	for _, c := range catalogs {
		if c == nil {
			continue
		}
		for _, r := range c.Resources {
			marked := map[string]bool{}
			for _, name := range r.Sensitive {
				marked[name] = true
			}
			for name, value := range r.Parameters {
				collectSecrets(value, marked[name], secretName.MatchString(name), found)
			}
		}
	}
	secrets := make([]string, 0, len(found))
	for s := range found {
		secrets = append(secrets, s)
	}
	// The longest first, or part of a secret would survive a shorter one.
	sort.Slice(secrets, func(i, j int) bool {
		if len(secrets[i]) != len(secrets[j]) {
			return len(secrets[i]) > len(secrets[j])
		}
		return secrets[i] < secrets[j]
	})
	pairs := make([]string, 0, 2*len(secrets))
	for _, s := range secrets {
		pairs = append(pairs, s, hiddenText)
	}
	return &redactor{known: strings.NewReplacer(pairs...)}
}

// collectSecrets adds the strings in value that are secrets: all of them
// when it is marked sensitive, or named like a secret. A path under a
// secret's name (private_key => /etc/ssl/x.pem) is where the secret is,
// not the secret.
func collectSecrets(value any, marked, named bool, found map[string]bool) {
	switch v := value.(type) {
	case string:
		if len(v) < minSecret || (!marked && !named) {
			return
		}
		if !marked && (strings.HasPrefix(v, "/") || ordinaryWords[strings.ToLower(v)]) {
			return
		}
		found[v] = true
	case []any:
		for _, item := range v {
			collectSecrets(item, marked, named, found)
		}
	case map[string]any:
		if isSensitiveValue(v) {
			collectSecrets(v["__pvalue"], true, named, found)
			return
		}
		for key, item := range v {
			collectSecrets(item, marked, named || secretName.MatchString(key), found)
		}
	}
}

// ordinaryWords are values of parameters named like a secret that would
// be found all over a catalog.
var ordinaryWords = map[string]bool{"true": true, "false": true, "undef": true, "present": true, "absent": true, "none": true, "root": true, "file": true, "enabled": true, "disabled": true}

func isSensitiveValue(v map[string]any) bool { return v["__ptype"] == "Sensitive" }

// isBinary reports whether v is a Binary, which arrives encoded: nothing
// in it could be recognised as a secret.
func isBinary(v any) bool {
	m, ok := v.(map[string]any)
	return ok && m["__ptype"] == "Binary"
}

// text hides the secrets in a value or a title.
func (r *redactor) text(s string) string {
	s = privateKey.ReplaceAllString(s, hiddenText)
	return urlLogin.ReplaceAllString(r.known.Replace(s), "${1}"+hiddenText+"@")
}

// setting hides what follows a secret's name in one line, as well.
func (r *redactor) setting(line string) string {
	return secretSetting.ReplaceAllString(r.text(line), "${1}"+hiddenText)
}

// message hides the secrets in an error message.
func (r *redactor) message(s string) string {
	lines := strings.Split(r.text(s), "\n")
	for i, line := range lines {
		lines[i] = secretAssignment.ReplaceAllString(line, "${1}"+hiddenText)
	}
	return strings.Join(lines, "\n")
}

// value hides the secrets in any parameter value.
func (r *redactor) value(value any) any {
	switch v := value.(type) {
	case string:
		lines := strings.Split(r.text(v), "\n")
		for i, line := range lines {
			lines[i] = secretSetting.ReplaceAllString(line, "${1}"+hiddenText)
		}
		return strings.Join(lines, "\n")
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = r.value(item)
		}
		return out
	case map[string]any:
		if isSensitiveValue(v) {
			return hiddenText
		}
		if isBinary(v) {
			return "[binary]"
		}
		out := make(map[string]any, len(v))
		for key, item := range v {
			if secretName.MatchString(key) {
				out[r.text(key)] = hiddenText
				continue
			}
			out[r.text(key)] = r.value(item)
		}
		return out
	}
	return value
}

// isSecret reports whether a parameter's value is never shown: it is
// marked sensitive on either side, or named like a secret.
func isSecret(name string, resources ...*taskcatalog.Resource) bool {
	if secretName.MatchString(name) {
		return true
	}
	for _, r := range resources {
		if r == nil {
			continue
		}
		for _, s := range r.Sensitive {
			if s == name {
				return true
			}
		}
	}
	return false
}
