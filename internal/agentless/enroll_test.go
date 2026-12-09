package agentless

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
)

// enrollRig is the SSH test server dressed as a Linux host the install
// script supports: a package manager on the PATH, and a puppet whose
// certname the test chooses. The script run is the test's own.
func enrollRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	bin := filepath.Join(r.ssh.tmp, "bin")
	if err := os.WriteFile(filepath.Join(bin, "apt-get"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.exec.puppetBin = filepath.Join(r.ssh.tmp, "puppet")
	return r
}

// installPuppet puts a puppet on the host that reports certname.
func installPuppet(t *testing.T, r *rig, certname string) {
	t.Helper()
	script := "#!/bin/sh\n[ \"$1 $2 $3\" = 'config print certname' ] && echo " + certname + "\n"
	if err := os.WriteFile(r.exec.puppetBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestEnrollScript_RunsTheScriptAndReadsTheCertname(t *testing.T) {
	r := enrollRig(t)
	installPuppet(t, r, "pe-web01.example.com")
	c := r.conn(1, "ops", "right-password")
	c.RunAs = "root"
	r.set("host1", c)

	// The script is fed on standard input to bash, run as root.
	script := "#!/usr/bin/env bash\nset -euo pipefail\necho \"switching ${USER:-x}\"\necho to-stderr >&2\n"
	got := r.exec.EnrollScript(context.Background(), "host1", []byte(script))
	if got.Reason != "" || got.Certname != "pe-web01.example.com" || got.ExitCode != 0 {
		t.Fatalf("result = %+v", got)
	}
	if !strings.Contains(got.Output, "switching") || !strings.Contains(got.Output, "to-stderr") {
		t.Errorf("output = %q", got.Output)
	}
	if !slices.ContainsFunc(r.ssh.commandLog(), func(c string) bool { return c == "sudo -n -u 'root' -- bash -s" }) {
		t.Errorf("commands = %q", r.ssh.commandLog())
	}
	if strings.Contains(strings.Join(r.ssh.commandLog(), " "), "right-password") || strings.Contains(got.Output, "right-password") {
		t.Error("the password reached a command or the output")
	}
}

func TestEnrollScript_ReadsTheCertnameTheScriptInstalled(t *testing.T) {
	r := enrollRig(t)
	// No agent before: the script installs it.
	script := "#!/usr/bin/env bash\nprintf '#!/bin/sh\\necho fresh01.example.com\\n' > " + r.exec.puppetBin + "\nchmod +x " + r.exec.puppetBin + "\n"
	got := r.exec.EnrollScript(context.Background(), "host1", []byte(script))
	if got.Reason != "" || got.Certname != "fresh01.example.com" {
		t.Fatalf("result = %+v", got)
	}
}

func TestEnrollScript_Failures(t *testing.T) {
	ctx := context.Background()

	t.Run("the script fails", func(t *testing.T) {
		r := enrollRig(t)
		installPuppet(t, r, "web01")
		got := r.exec.EnrollScript(ctx, "host1", []byte("echo 'E: no openvox-agent here' >&2\nexit 3\n"))
		if got.ExitCode != 3 || !strings.Contains(got.Reason, "status 3") || !strings.Contains(got.Output, "no openvox-agent") || got.Certname != "web01" {
			t.Errorf("result = %+v", got)
		}
	})
	t.Run("an unsupported platform", func(t *testing.T) {
		r := enrollRig(t)
		_ = os.Remove(filepath.Join(r.ssh.tmp, "bin", "apt-get"))
		if hasPackageManager() {
			t.Skip("this host has a supported package manager on its PATH")
		}
		got := r.exec.EnrollScript(ctx, "host1", []byte("touch "+filepath.Join(r.ssh.tmp, "ran")+"\n"))
		if got.Reason != ReasonUnsupportedPlatform {
			t.Errorf("result = %+v", got)
		}
		if _, err := os.Stat(filepath.Join(r.ssh.tmp, "ran")); err == nil {
			t.Error("the script ran on an unsupported platform")
		}
	})
	t.Run("an untrusted host key", func(t *testing.T) {
		r := enrollRig(t)
		c := r.conn(1, "ops", "right-password")
		c.PinnedKey = nil
		r.set("host1", c)
		if got := r.exec.EnrollScript(ctx, "host1", []byte("exit 0\n")); !strings.Contains(got.Reason, "host key") {
			t.Errorf("result = %+v", got)
		}
		if n, _ := r.ssh.attempts(); n != 0 {
			t.Error("the password was offered to an untrusted host")
		}
	})
	t.Run("sudo refuses", func(t *testing.T) {
		r := enrollRig(t)
		c := r.conn(1, "ops", "right-password")
		c.RunAs = "root"
		r.set("host1", c)
		r.ssh.setSudoRefuses(true)
		if got := r.exec.EnrollScript(ctx, "host1", []byte("exit 0\n")); !strings.Contains(got.Reason, "run-as") {
			t.Errorf("result = %+v", got)
		}
	})
	t.Run("the script hangs", func(t *testing.T) {
		r := enrollRig(t)
		r.exec.enrollTimeout = 200 * time.Millisecond
		if got := r.exec.EnrollScript(ctx, "host1", []byte("sleep 5\n")); !strings.Contains(got.Reason, "did not finish") {
			t.Errorf("result = %+v", got)
		}
	})
	t.Run("no certname after", func(t *testing.T) {
		r := enrollRig(t)
		if got := r.exec.EnrollScript(ctx, "host1", []byte("exit 0\n")); !strings.Contains(got.Reason, "certname could not be read") {
			t.Errorf("result = %+v", got)
		}
	})
}

func hasPackageManager() bool {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		for _, tool := range []string{"apt-get", "dnf", "yum"} {
			if _, err := os.Stat(filepath.Join(dir, tool)); err == nil {
				return true
			}
		}
	}
	return false
}

func TestReplaceWithNode_MovesPinsAndRemovesTheTarget(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	cred, err := s.CreateCredential(ctx, "shared-ops", Login{Username: "ops", Secrets: Secrets{Password: str("shared-pass")}}, "t")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTarget(ctx, TargetInput{Name: "pe-web", Address: "10.0.0.7", CredentialID: &cred.ID}, "t"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTarget(ctx, TargetInput{Name: "pe-db", Address: "10.0.0.8", Login: Login{Username: "ops", Secrets: Secrets{Password: str("own-pass")}}}, "t"); err != nil {
		t.Fatal(err)
	}
	var web, both int64
	for i, g := range []struct {
		name string
		id   *int64
	}{{"Web Servers", &web}, {"Everything", &both}} {
		if err := s.pool.QueryRow(ctx, `INSERT INTO node_groups (name, priority, parent_id) SELECT $1, $2, id FROM node_groups WHERE is_root RETURNING id`, g.name, 50+i).Scan(g.id); err != nil {
			t.Fatal(err)
		}
	}
	// "Everything" already pins the node as well as the target.
	for _, pin := range []struct {
		group    int64
		certname string
	}{{web, "pe-web"}, {both, "pe-web"}, {both, "web01.example.com"}, {web, "pe-db"}} {
		if _, err := s.pool.Exec(ctx, `INSERT INTO node_group_pins (group_id, certname) VALUES ($1, $2)`, pin.group, pin.certname); err != nil {
			t.Fatal(err)
		}
	}

	groups, err := s.ReplaceWithNode(ctx, "pe-web", "web01.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(groups, sortedIDs(web, both)) {
		t.Errorf("groups = %v", groups)
	}
	pins := func(certname string) []int64 {
		rows, _ := s.pool.Query(ctx, `SELECT group_id FROM node_group_pins WHERE certname = $1 ORDER BY group_id`, certname)
		var out []int64
		for rows.Next() {
			var id int64
			_ = rows.Scan(&id)
			out = append(out, id)
		}
		return out
	}
	if got := pins("web01.example.com"); !slices.Equal(got, sortedIDs(web, both)) {
		t.Errorf("node pins = %v", got)
	}
	if got := pins("pe-web"); len(got) != 0 {
		t.Errorf("target still pinned in %v", got)
	}
	if _, err := s.GetTargetByName(ctx, "pe-web"); !errors.Is(err, ErrNotFound) {
		t.Errorf("target still exists: %v", err)
	}
	// The shared credential stays; the other target is untouched.
	if _, err := s.GetCredential(ctx, cred.ID); err != nil {
		t.Errorf("shared credential: %v", err)
	}
	if got := pins("pe-db"); !slices.Equal(got, []int64{web}) {
		t.Errorf("other target's pins = %v", got)
	}

	// A target whose own login is deleted with it, enrolled under its own name.
	if _, err := s.ReplaceWithNode(ctx, "pe-db", "pe-db"); err != nil {
		t.Fatal(err)
	}
	if got := pins("pe-db"); !slices.Equal(got, []int64{web}) {
		t.Errorf("same-name pins = %v", got)
	}
	if _, err := s.GetTargetByName(ctx, "pe-db"); !errors.Is(err, ErrNotFound) {
		t.Errorf("target still exists: %v", err)
	}
	if _, err := s.ReplaceWithNode(ctx, "pe-db", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("replacing a gone target = %v", err)
	}
}

func sortedIDs(ids ...int64) []int64 {
	out := append([]int64(nil), ids...)
	slices.Sort(out)
	return out
}

func TestEnroller_ReplaceRecordsIt(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	if _, err := s.CreateTarget(ctx, TargetInput{Name: "pe-app", Address: "10.0.0.9", Login: Login{Username: "ops", Secrets: Secrets{Password: str("pw-app")}}}, "t"); err != nil {
		t.Fatal(err)
	}
	var audits []auditlog.Event
	var activity []string
	changed := 0
	en := NewEnroller(EnrollerConfig{Store: s,
		Audit:    func(e auditlog.Event) { audits = append(audits, e) },
		Activity: func(action, actor, summary string) { activity = append(activity, actor+" "+action+": "+summary) },
		Changed:  func() { changed++ }})
	if _, err := en.Replace(ctx, "pe-app", "app01.example.com", "alice"); err != nil {
		t.Fatal(err)
	}
	if len(audits) != 1 || audits[0].Action != "agentless.target.enrolled" || audits[0].Actor != "alice" || changed != 1 {
		t.Errorf("audits %+v, changed %d", audits, changed)
	}
	if len(activity) != 1 || !strings.Contains(activity[0], "app01.example.com") {
		t.Errorf("activity = %v", activity)
	}
	if strings.Contains(formatAll(audits), "pw-app") {
		t.Error("the audit carries the target's password")
	}
}
