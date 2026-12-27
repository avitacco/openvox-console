package openvoxserverinit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The parts of openvoxserver's own auth.conf these rules interact with.
const (
	stockTail = `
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
	// Version 8 lets every certificate clear the environment cache.
	authConf8 = `authorization: {
    version: 1
    rules: [
        {
            match-request: { path: "/puppet-admin-api/v1/environment-cache", type: path, method: delete }
            allow: "*"
            sort-order: 200
            name: "puppet admin api clear caches"
        },` + stockTail

	// Version 9 lets only pp_cli_auth certificates.
	authConf9 = `authorization: {
    version: 1
    rules: [
        {
            match-request: { path: "/puppet-admin-api/v1/environment-cache", type: path, method: delete }
            allow: { extensions: { pp_cli_auth: "true" } }
            sort-order: 500
            name: "primary can clean cache after code deploy"
        },` + stockTail

	// What the two scripts this one replaced left behind, and a rule of
	// the operator's own.
	authConfOldRules = `authorization: {
    version: 1
    rules: [
        {
            match-request: { path: "/puppet/v3/environment_classes", type: path, method: get }
            allow: "old-console"
            sort-order: 500
            name: "openvox console class discovery"
        },
        {
            match-request: { path: "^/puppet/v4/catalog/?$", type: regex, method: post }
            allow: "old-console"
            sort-order: 400
            name: "openvox console catalog previews"
        },
        {
            match-request: { path: "/mine", type: path }
            allow: "me"
            sort-order: 300
            name: "my own rule"
        },` + stockTail
)

const (
	cacheRule   = `"name": "openvox console environment cache"`
	classRule   = `"name": "openvox console class discovery"`
	previewRule = `"name": "openvox console catalog previews"`
)

// hoconRuby returns a ruby with the hocon gem, as openvoxserver's image
// has. CI runs these tests inside that image and sets
// CONSOLE_TEST_REQUIRE_HOCON, so there they cannot be skipped unnoticed.
func hoconRuby(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{"/opt/puppetlabs/puppet/bin/ruby", "ruby"} {
		if exec.Command(candidate, "-rhocon", "-e", "1").Run() == nil {
			return candidate
		}
	}
	if os.Getenv("CONSOLE_TEST_REQUIRE_HOCON") != "" {
		t.Fatal("no ruby with the hocon gem")
	}
	t.Skip("no ruby with the hocon gem")
	return ""
}

type accessEnv struct {
	t          *testing.T
	auth, ruby string
}

func newAccessEnv(t *testing.T, ruby, content string) *accessEnv {
	t.Helper()
	path := filepath.Join(t.TempDir(), "auth.conf")
	if err := os.WriteFile(path, []byte(content), 0o664); err != nil {
		t.Fatal(err)
	}
	return &accessEnv{t: t, auth: path, ruby: ruby}
}

// start runs the script as a container start with these settings does. It
// must always exit 0: the server has to start whatever happens here.
func (e *accessEnv) start(settings ...string) (authConf, output string) {
	e.t.Helper()
	cmd := exec.Command("sh", "20-console-access.sh")
	cmd.Env = append(os.Environ(), "CONSOLE_ACCESS_AUTH_CONF="+e.auth, "CONSOLE_ACCESS_RUBY="+e.ruby,
		"CONSOLE_CERTNAME=", "CLASS_DISCOVERY_CERTNAME=", "CATALOG_PREVIEW_CERTNAME=")
	cmd.Env = append(cmd.Env, settings...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		e.t.Fatalf("script failed: %v\n%s", err, out)
	}
	b, err := os.ReadFile(e.auth)
	if err != nil {
		e.t.Fatal(err)
	}
	return string(b), string(out)
}

func wantOnce(t *testing.T, conf string, names ...string) {
	t.Helper()
	for _, name := range names {
		if n := strings.Count(conf, name); n != 1 {
			t.Errorf("%s appears %d times, want once:\n%s", name, n, conf)
		}
	}
}

func TestConsoleAccess_AddsItsRulesOnceAndKeepsTheStockOnes(t *testing.T) {
	ruby := hoconRuby(t)
	for name, tc := range map[string]struct{ conf, stock string }{
		"version 8": {authConf8, "puppet admin api clear caches"},
		"version 9": {authConf9, "primary can clean cache after code deploy"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newAccessEnv(t, ruby, tc.conf)
			first, out := e.start()
			wantOnce(t, first, cacheRule, classRule, tc.stock, "puppetlabs v4 catalog for services", "puppetlabs deny all")
			if strings.Contains(first, previewRule) {
				t.Error("previews are on without being asked for")
			}
			if !strings.Contains(first, `"console"`) || !strings.Contains(first, `"sort-order": 400`) {
				t.Errorf("the default certificate is not allowed ahead of the stock rule:\n%s", first)
			}
			if !strings.Contains(out, "console-access:") {
				t.Errorf("output = %q, want it to say what it did", out)
			}

			info, _ := os.Stat(e.auth)
			if info.Mode().Perm()&0o600 != 0o600 {
				t.Errorf("mode = %v", info.Mode())
			}
			second, out := e.start()
			again, _ := os.Stat(e.auth)
			if second != first || !again.ModTime().Equal(info.ModTime()) || !os.SameFile(info, again) {
				t.Error("a second start rewrote the file")
			}
			if out != "" {
				t.Errorf("second start printed %q, want nothing", out)
			}
		})
	}
}

func TestConsoleAccess_KeepsTheFilesMode(t *testing.T) {
	e := newAccessEnv(t, hoconRuby(t), authConf9)
	if err := os.Chmod(e.auth, 0o640); err != nil {
		t.Fatal(err)
	}
	e.start()
	info, err := os.Stat(e.auth)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, want 0640", info.Mode().Perm())
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(e.auth), "auth.conf.*"))
	if len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

func TestConsoleAccess_CertificateName(t *testing.T) {
	ruby := hoconRuby(t)
	for name, tc := range map[string]struct {
		settings []string
		want     string
	}{
		"neither":          {nil, "console"},
		"CONSOLE_CERTNAME": {[]string{"CONSOLE_CERTNAME=new"}, "new"},
		"older setting":    {[]string{"CLASS_DISCOVERY_CERTNAME=older"}, "older"},
		"both":             {[]string{"CONSOLE_CERTNAME=new", "CLASS_DISCOVERY_CERTNAME=older"}, "new"},
	} {
		t.Run(name, func(t *testing.T) {
			got, _ := newAccessEnv(t, ruby, authConf9).start(tc.settings...)
			for _, certname := range []string{"console", "new", "older"} {
				// Once in the cache rule's list, once in the class rule.
				want := 0
				if certname == tc.want {
					want = 2
				}
				if n := strings.Count(got, `"`+certname+`"`); n != want {
					t.Errorf("%q is named %d times, want %d:\n%s", certname, n, want, got)
				}
			}
		})
	}
}

func TestConsoleAccess_RenamedCertificateLosesAccess(t *testing.T) {
	e := newAccessEnv(t, hoconRuby(t), authConf9)
	e.start()
	got, _ := e.start("CONSOLE_CERTNAME=other")
	wantOnce(t, got, cacheRule, classRule)
	if strings.Contains(got, `"console"`) {
		t.Errorf("the old name still has access:\n%s", got)
	}
}

func TestConsoleAccess_PreviewsOnThenOff(t *testing.T) {
	e := newAccessEnv(t, hoconRuby(t), authConf9)
	on, _ := e.start("CATALOG_PREVIEW_CERTNAME=console")
	wantOnce(t, on, previewRule, cacheRule, classRule)
	off, _ := e.start()
	if strings.Contains(off, previewRule) {
		t.Errorf("the rule stayed after the setting was removed:\n%s", off)
	}
	wantOnce(t, off, cacheRule, classRule)
}

func TestConsoleAccess_ReplacesTheOldScriptsRules(t *testing.T) {
	got, _ := newAccessEnv(t, hoconRuby(t), authConfOldRules).start()
	wantOnce(t, got, cacheRule, classRule, "my own rule")
	if strings.Contains(got, "old-console") || strings.Contains(got, previewRule) {
		t.Errorf("a rule of the old scripts is still there:\n%s", got)
	}
}

func TestConsoleAccess_FailuresAreLoggedAndChangeNothing(t *testing.T) {
	ruby := hoconRuby(t)
	t.Run("unwritable file", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can write anything")
		}
		e := newAccessEnv(t, ruby, authConf9)
		if err := os.Chmod(e.auth, 0o444); err != nil {
			t.Fatal(err)
		}
		got, out := e.start()
		if got != authConf9 {
			t.Error("the file changed")
		}
		if !strings.Contains(out, "ERROR") || !strings.Contains(out, e.auth) || !strings.Contains(out, "ermission denied") {
			t.Errorf("output = %q, want the file and the problem", out)
		}
	})
	t.Run("not a configuration file", func(t *testing.T) {
		e := newAccessEnv(t, ruby, "authorization: {")
		got, out := e.start()
		if got != "authorization: {" || !strings.Contains(out, "ERROR") || !strings.Contains(out, e.auth) {
			t.Errorf("file = %q, output = %q", got, out)
		}
	})
	t.Run("no rules in it", func(t *testing.T) {
		e := newAccessEnv(t, ruby, "other: 1\n")
		if got, out := e.start(); got != "other: 1\n" || !strings.Contains(out, "ERROR") {
			t.Errorf("file = %q, output = %q", got, out)
		}
	})
}

// Runs everywhere, unlike the others: it needs no ruby.
func TestConsoleAccess_NoRubyIsLoggedAndDoesNotStopTheServer(t *testing.T) {
	e := newAccessEnv(t, "/nonexistent/ruby", authConf9)
	got, out := e.start()
	if got != authConf9 {
		t.Error("the file changed")
	}
	if !strings.Contains(out, "ERROR") || !strings.Contains(out, e.auth) {
		t.Errorf("output = %q, want an error naming the file", out)
	}
}
