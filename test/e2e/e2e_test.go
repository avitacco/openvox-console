//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// settings come from the environment, so the same test runs on images
// built from the commit (CI, make e2e) and on published ones.
func setting(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

const (
	adminPassword = "e2e-only-not-a-real-password"
	// stepTimeout bounds one wait. Everything waits for a result, never
	// for a fixed time, so this only decides when to give up.
	stepTimeout = 5 * time.Minute
)

type stack struct {
	t       *testing.T
	ctx     context.Context
	dir     string
	project string
	env     []string
	base    string
	token   string
	started time.Time
}

// step logs what is being done and how long the test has taken so far.
func (s *stack) step(format string, args ...any) {
	s.t.Helper()
	s.t.Logf("[%4.0fs] %s", time.Since(s.started).Seconds(), fmt.Sprintf(format, args...))
}

func (s *stack) run(name string, args ...string) (string, error) {
	cmd := exec.CommandContext(s.ctx, name, args...)
	cmd.Env = s.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (s *stack) must(name string, args ...string) string {
	s.t.Helper()
	out, err := s.run(name, args...)
	if err != nil {
		s.t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return out
}

func (s *stack) composeArgs(args ...string) []string {
	return append([]string{"compose", "--project-name", s.project, "--env-file", filepath.Join(s.dir, "env"),
		"-f", "../../docker-compose.yml", "-f", "compose.yml"}, args...)
}

func (s *stack) compose(args ...string) string {
	s.t.Helper()
	return s.must("docker", s.composeArgs(args...)...)
}

func (s *stack) write(name, content string) {
	s.t.Helper()
	path := filepath.Join(s.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	// World-readable: the containers read these as users of their own.
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

// waitFor polls until ok returns nil.
func (s *stack) waitFor(what string, ok func() error) {
	s.t.Helper()
	deadline := time.Now().Add(stepTimeout)
	for {
		err := ok()
		if err == nil {
			return
		}
		if time.Now().After(deadline) || s.ctx.Err() != nil {
			s.t.Fatalf("gave up waiting for %s: %v", what, err)
		}
		time.Sleep(time.Second)
	}
}

// api calls the console and decodes a 2xx answer into out.
func (s *stack) api(method, path string, body, out any) error {
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(s.ctx, method, s.base+path, &payload)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, answer)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(answer, out)
}

type deploy struct {
	ID               int64           `json:"id"`
	Status           string          `json:"status"`
	Activation       string          `json:"activation"`
	ActivationDetail json.RawMessage `json:"activationDetail"`
}

func (s *stack) login() {
	s.t.Helper()
	var answer struct {
		AccessToken string `json:"accessToken"`
	}
	s.token = ""
	if err := s.api("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": adminPassword}, &answer); err != nil {
		s.t.Fatal(err)
	}
	if s.token = answer.AccessToken; s.token == "" {
		s.t.Fatal("logging in returned no access token")
	}
}

// push commits version to the control repository. It is in a manifest and
// in a Ruby function, which is what openvoxserver keeps in memory; it
// reads templates and Hiera data afresh each time, so a test of those
// would pass with the bug this one exists for.
func (s *stack) push(version string) {
	s.t.Helper()
	s.write("work/Puppetfile", "# no modules\n")
	s.write("work/environment.conf", "modulepath = site\n")
	s.write("work/manifests/site.pp", "node default {\n  notify { \"manifest="+version+" function=${e2e::version()}\": }\n}\n")
	s.write("work/site/e2e/lib/puppet/functions/e2e/version.rb",
		"Puppet::Functions.create_function(:'e2e::version') do\n  def version\n    '"+version+"'\n  end\nend\n")
	work, bare := filepath.Join(s.dir, "work"), filepath.Join(s.dir, "git", "control-repo.git")
	if _, err := os.Stat(bare); errors.Is(err, os.ErrNotExist) {
		s.must("git", "init", "-q", "--bare", "-b", "production", bare)
		s.must("git", "init", "-q", "-b", "production", work)
	}
	git := func(args ...string) {
		s.must("git", append([]string{"-C", work, "-c", "user.name=e2e", "-c", "user.email=e2e@localhost", "-c", "commit.gpgsign=false"}, args...)...)
	}
	git("add", "-A")
	git("commit", "-q", "-m", version)
	git("push", "-q", bare, "production")
	// What plain HTTP serves instead of asking git.
	s.must("git", "-C", bare, "update-server-info")
}

// deploy pushes version, deploys it, and checks what the console says
// about it.
func (s *stack) deploy(version, wantActivation string) deploy {
	s.t.Helper()
	s.push(version)
	var d deploy
	if err := s.api("POST", "/api/v1/code-deploys", map[string]string{"environment": "production"}, &d); err != nil {
		s.t.Fatalf("deploying %s: %v", version, err)
	}
	s.step("deployed %s: %s, %q", version, d.Status, d.Activation)
	if d.Status != "succeeded" {
		s.t.Fatalf("deploying %s: status %q", version, d.Status)
	}
	if d.Activation != wantActivation {
		// Not fatal: what the node gets is the point, and it is worth
		// knowing even when the console is wrong or too old to say.
		s.t.Errorf("deploying %s: activation %q, want %q: %s", version, d.Activation, wantActivation, d.ActivationDetail)
	}
	return d
}

// nodeGets runs the agent and checks which version its catalog has.
func (s *stack) nodeGets(version string) {
	s.t.Helper()
	// Exit code 2 is a run that changed something, as notify does.
	out, err := s.run("docker", s.composeArgs("run", "--rm", "-T", "--quiet-pull", "agent", "agent", "-t", "--server", "openvoxserver", "--certname", "e2e-node")...)
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 2) {
		s.t.Fatalf("the agent run failed: %v\n%s", err, out)
	}
	if want := "manifest=" + version + " function=" + version; !strings.Contains(out, want) {
		s.t.Fatalf("the node's catalog does not have %q:\n%s", want, out)
	}
	s.step("the node gets %s", version)
}

// clearAs asks openvoxserver to forget an environment that does not exist,
// with the console's certificate, and returns the HTTP status.
func (s *stack) clearAs(certname string) string {
	ssl := "/etc/puppetlabs/puppet/ssl"
	out, _ := s.run("docker", s.composeArgs("exec", "-T", "openvoxserver", "curl", "-sS", "-o", "/dev/null", "-w", "%{http_code}", "-X", "DELETE",
		"--cert", ssl+"/certs/"+certname+".pem", "--key", ssl+"/private_keys/"+certname+".pem", "--cacert", ssl+"/certs/ca.pem",
		"https://openvoxserver:8140/puppet-admin-api/v1/environment-cache?environment=e2e_probe")...)
	return out
}

// allow makes certname the one the server image's rules are for, and has
// the running server read them, without restarting its container.
func (s *stack) allow(certname, wantForConsole string) {
	s.t.Helper()
	s.compose("exec", "-T", "-e", "CONSOLE_CERTNAME="+certname, "openvoxserver", "/container-custom-entrypoint.d/20-console-access.sh")
	s.compose("exec", "-T", "openvoxserver", "pkill", "-HUP", "-f", "puppet-server-release.jar")
	s.waitFor("openvoxserver to reload its rules", func() error {
		if got := s.clearAs("console"); got != wantForConsole {
			return fmt.Errorf("the console's certificate gets %s, want %s", got, wantForConsole)
		}
		return nil
	})
}

func (s *stack) serverContainer() (id, startedAt string) {
	s.t.Helper()
	id = strings.TrimSpace(s.compose("ps", "-q", "openvoxserver"))
	return id, strings.TrimSpace(s.must("docker", "inspect", "-f", "{{.State.StartedAt}} restarts={{.RestartCount}}", id))
}

func start(t *testing.T) *stack {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	t.Cleanup(cancel)
	dir, err := os.MkdirTemp("", "openvox-console-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	s := &stack{t: t, ctx: ctx, dir: dir, project: fmt.Sprintf("oc-e2e-%d", os.Getpid()), started: time.Now()}
	// Nothing else from this environment: a developer's CONSOLE_ settings
	// must not change what is tested.
	for _, name := range []string{"PATH", "HOME", "DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_CONFIG", "XDG_RUNTIME_DIR"} {
		if v, ok := os.LookupEnv(name); ok {
			s.env = append(s.env, name+"="+v)
		}
	}

	image := func(name, variable, fallback string) string {
		ref := setting(variable, fallback)
		i := strings.LastIndex(ref, ":")
		if i < 0 {
			t.Fatalf("%s=%q has no tag", variable, ref)
		}
		return fmt.Sprintf("%s_IMAGE=%s\n%s_IMAGE_TAG=%s\n", name, ref[:i], name, ref[i+1:])
	}
	s.write("env", image("CONSOLE", "E2E_CONSOLE_IMAGE", "openvox-console:e2e")+
		image("OPENVOXSERVER", "E2E_SERVER_IMAGE", "openvox-console-server:e2e")+
		"CONSOLE_BASE_URL=http://console:8080\n"+
		"CONSOLE_NODE_TRANSPORT_PUBLIC_ADDR=node-transport:8142\n"+
		"CONSOLE_BOOTSTRAP_ADMIN_USERNAME=admin\n"+
		"OPENVOXDB_POSTGRES_PASSWORD=e2e\n"+
		// The test's node is not signed by hand.
		"OPENVOXSERVER_AUTOSIGN=true\n"+
		// Any free ports.
		"CONSOLE_HTTP_PORT=127.0.0.1:0\nCONSOLE_NODE_TRANSPORT_PORT=127.0.0.1:0\nOPENVOXSERVER_PORT=127.0.0.1:0\n"+
		"CONSOLE_CERTS_DIR="+dir+"/certs\nCONSOLE_SECRETS_DIR="+dir+"/secrets\nE2E_REPO_DIR="+dir+"/git\n")
	s.write("secrets/console_postgres_password", "e2e")
	s.write("secrets/console_postgres_dsn", "postgres://console:e2e@console-postgres:5432/console?sslmode=disable")
	s.write("secrets/console_bootstrap_admin_password", adminPassword)
	s.write("secrets/enc_bridge_token", "")
	s.write("certs/.keep", "")
	s.push("v0")

	t.Cleanup(func() {
		if logs := os.Getenv("E2E_LOG_DIR"); logs != "" && t.Failed() {
			s.saveLogs(logs)
		}
		if os.Getenv("E2E_KEEP") != "" {
			t.Logf("E2E_KEEP is set: the console is at %s (admin / %s); its files are in %s\nremove it with: docker compose -p %s down -v", s.base, adminPassword, s.dir, s.project)
			return
		}
		// Its own context: s.ctx may be what ran out.
		s.ctx = context.WithoutCancel(ctx)
		if out, err := s.run("docker", s.composeArgs("--profile", "agent", "down", "-v", "--timeout", "5")...); err != nil {
			t.Logf("could not remove the stack: %v\n%s", err, out)
		}
		_ = os.RemoveAll(s.dir)
	})

	s.step("starting the certificate authority")
	s.compose("up", "-d", "--wait", "openvoxserver")
	// The install guide's own commands.
	s.compose("exec", "-T", "openvoxserver", "puppetserver", "ca", "generate", "--certname", "console")
	s.compose("exec", "-T", "openvoxserver", "puppetserver", "ca", "generate", "--certname", "node-transport", "--subject-alt-names", "console.example.com,node-transport")
	for from, to := range map[string]string{
		"certs/console.pem": "console-cert.pem", "private_keys/console.pem": "console-key.pem", "certs/ca.pem": "ca.pem",
		"certs/node-transport.pem": "node-transport-cert.pem", "private_keys/node-transport.pem": "node-transport-key.pem",
	} {
		s.compose("cp", "openvoxserver:/etc/puppetlabs/puppet/ssl/"+from, filepath.Join(dir, "certs", to))
	}
	s.must("openssl", "ecparam", "-genkey", "-name", "prime256v1", "-noout", "-out", filepath.Join(dir, "certs", "rbac-signing-key.pem"))

	s.step("starting everything else")
	s.compose("up", "-d", "--wait")
	s.base = "http://" + strings.TrimSpace(s.compose("port", "console", "8080"))
	s.login()

	var token struct {
		Token string `json:"token"`
	}
	if err := s.api("POST", "/api/v1/service-tokens", map[string]any{"name": "enc-bridge", "permissions": []string{"enc:read"}}, &token); err != nil || token.Token == "" {
		t.Fatalf("no token for enc-bridge: %v", err)
	}
	s.write("secrets/enc_bridge_token", token.Token)
	return s
}

func (s *stack) saveLogs(dir string) {
	s.ctx = context.WithoutCancel(s.ctx)
	_ = os.MkdirAll(dir, 0o755)
	for _, service := range []string{"console", "openvoxserver", "openvoxdb", "git"} {
		out, _ := s.run("docker", s.composeArgs("logs", "--no-color", "--timestamps", service)...)
		_ = os.WriteFile(filepath.Join(dir, service+".log"), []byte(out), 0o644)
	}
	out, _ := s.run("docker", s.composeArgs("ps", "-a")...)
	_ = os.WriteFile(filepath.Join(dir, "ps.txt"), []byte(out), 0o644)
}

// TestDeployedCodeReachesANode is the whole of it. The steps depend on each
// other, so the first that fails ends it.
func TestDeployedCodeReachesANode(t *testing.T) {
	s := start(t)

	container, startedAt := s.serverContainer()
	retry := func(d deploy) {
		t.Helper()
		var got deploy
		if err := s.api("POST", fmt.Sprintf("/api/v1/code-deploys/%d/activate", d.ID), nil, &got); err != nil {
			t.Fatalf("retrying: %v", err)
		}
		if got.ID != d.ID || got.Activation != "live" {
			t.Fatalf("after a retry the deploy is %+v (%s), want it live", got, got.ActivationDetail)
		}
		s.step("retried deploy %d: %q", d.ID, got.Activation)
	}

	// 1 and 2: a change reaches a server that has compiled the code before
	// it.
	s.deploy("v1", "live")
	s.nodeGets("v1")
	s.deploy("v2", "live")
	s.nodeGets("v2")

	// 3: this test can see stale code. Without the console's access the
	// node stays on v2, and the console says so. The reload empties the
	// server's cache, so the node has to fill it with v2 again first.
	s.allow("nobody", "403")
	s.nodeGets("v2")
	refused := s.deploy("v3", "not_live")
	if !strings.Contains(string(refused.ActivationDetail), `"refused"`) {
		t.Errorf("detail = %s, want a refusal", refused.ActivationDetail)
	}
	s.nodeGets("v2")

	// 4: with access back, a retry makes the same deploy live.
	s.allow("console", "204")
	retry(refused)
	s.nodeGets("v3")

	// 5: the reload in 4 emptied the cache too, so it does not show that
	// the retry itself does anything. A server that is only cut off from
	// the network keeps its cache.
	network := s.project + "_default"
	s.must("docker", "network", "disconnect", network, container)
	unreachable := s.deploy("v4", "not_live")
	if !strings.Contains(string(unreachable.ActivationDetail), `"unreachable"`) {
		t.Errorf("detail = %s, want it unreachable", unreachable.ActivationDetail)
	}
	s.must("docker", "network", "connect", "--alias", "openvoxserver", network, container)
	s.waitFor("openvoxserver to be back on the network", func() error {
		if got := s.clearAs("console"); got != "204" {
			return fmt.Errorf("got %q", got)
		}
		return nil
	})
	s.nodeGets("v3")
	retry(unreachable)
	s.nodeGets("v4")

	// Throughout, only the test's own certificate has access, and nothing
	// was restarted.
	s.compose("exec", "-T", "openvoxserver", "puppetserver", "ca", "generate", "--certname", "another-node")
	if got := s.clearAs("another-node"); got != "403" {
		t.Errorf("another node's certificate may clear the cache: got %s, want 403", got)
	}
	if id, at := s.serverContainer(); id != container || at != startedAt {
		t.Errorf("openvoxserver was restarted: %s (%s), was %s (%s)", id, at, container, startedAt)
	}
	s.step("done")
}
