package openvoxserverinit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// stockAuthConf is the shape of openvoxserver's own auth.conf, down to
// the rule that denies catalog compiles to everyone.
const stockAuthConf = `authorization: {
    version: 1
    rules: [
        {
            match-request: { path: "^/puppet/v4/catalog/?$", type: regex, method: post }
            deny: "*"
            sort-order: 500
            name: "puppetlabs v4 catalog for services"
        },
        {
            match-request: { path: "/", type: path }
            deny: "*"
            sort-order: 999
            name: "puppetlabs deny all"
        }
    ]
}
`

const previewRuleName = "openvox console catalog previews"

// previewScript runs the script over auth and returns auth.conf after it.
func previewScript(t *testing.T, auth, ruby, certname string) string {
	t.Helper()
	cmd := exec.Command("sh", "40-allow-catalog-previews.sh")
	cmd.Env = append(os.Environ(), "CATALOG_PREVIEW_AUTH_CONF="+auth, "CATALOG_PREVIEW_RUBY="+ruby, "CATALOG_PREVIEW_CERTNAME="+certname)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("script failed: %v\n%s", err, out)
	}
	b, err := os.ReadFile(auth)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newAuthConf(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "auth.conf")
	if err := os.WriteFile(path, []byte(stockAuthConf), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCatalogPreviews_OffByDefault(t *testing.T) {
	// A ruby that fails: nothing may even be rewritten.
	if got := previewScript(t, newAuthConf(t), "false", ""); got != stockAuthConf {
		t.Errorf("auth.conf changed with previews off:\n%s", got)
	}
}

// Needs a ruby with the hocon gem, as openvoxserver's image has. Run
// there with a compiled test binary; the evidence of
// add-change-previews says how.
func TestCatalogPreviews_AddsCorrectsAndRemovesTheRule(t *testing.T) {
	ruby := ""
	for _, candidate := range []string{"/opt/puppetlabs/puppet/bin/ruby", "ruby"} {
		if exec.Command(candidate, "-rhocon", "-e", "1").Run() == nil {
			ruby = candidate
			break
		}
	}
	if ruby == "" {
		t.Skip("no ruby with the hocon gem")
	}
	auth := newAuthConf(t)

	first := previewScript(t, auth, ruby, "console")
	if strings.Count(first, previewRuleName) != 1 || !strings.Contains(first, `"allow": "console"`) {
		t.Fatalf("the rule was not added:\n%s", first)
	}
	if !strings.Contains(first, `"sort-order": 400`) {
		t.Error("the rule must come before the default one, which denies everyone")
	}
	if !strings.Contains(first, "puppetlabs v4 catalog for services") || !strings.Contains(first, "puppetlabs deny all") {
		t.Error("a default rule was lost")
	}
	if again := previewScript(t, auth, ruby, "console"); again != first {
		t.Errorf("a second start changed the file:\n%s", again)
	}
	renamed := previewScript(t, auth, ruby, "other")
	if strings.Count(renamed, previewRuleName) != 1 || strings.Contains(renamed, `"allow": "console"`) || !strings.Contains(renamed, `"allow": "other"`) {
		t.Errorf("the rule still allows the old name:\n%s", renamed)
	}
	if off := previewScript(t, auth, ruby, ""); strings.Contains(off, previewRuleName) {
		t.Errorf("the rule stayed after the setting was removed:\n%s", off)
	}
}
