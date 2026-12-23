package nodeagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// benchNode is a node with the given OS and files, whose oscap answers
// from testdata/benchmark, captured from real scans and cut down.
type benchNode struct {
	b       *Benchmarker
	fixture string
	exists  map[string]bool
	content string
	calls   []taskCommand
	scan    func(ctx context.Context, results string) (code int, timedOut bool, err error)
}

func newBenchNode(t *testing.T, osRelease, contentName, fixture string) *benchNode {
	t.Helper()
	dir := t.TempDir()
	n := &benchNode{fixture: fixture, exists: map[string]bool{oscapBin: true, niceBin: true, ioniceBin: true}}
	release := filepath.Join(dir, "os-release")
	n.content = filepath.Join(dir, "content")
	if err := errors.Join(os.WriteFile(release, []byte(osRelease), 0o600), os.Mkdir(n.content, 0o700)); err != nil {
		t.Fatal(err)
	}
	if contentName != "" {
		f := filepath.Join(n.content, contentName)
		if err := os.WriteFile(f, []byte("content"), 0o600); err != nil {
			t.Fatal(err)
		}
		n.exists[f] = true
	}
	n.b = NewBenchmarker(Config{TaskCacheDir: filepath.Join(dir, "agent", "tasks")}, n.run, func(p string) bool { return n.exists[p] }, "linux", nil)
	n.b.osRelease, n.b.contentDir = release, n.content
	return n
}

func (n *benchNode) run(ctx context.Context, c taskCommand) (string, string, int, bool, error) {
	n.calls = append(n.calls, c)
	argv := append([]string{c.Name}, c.Args...)
	switch {
	case slices.Contains(argv, "--version"):
		return "OpenSCAP command line tool (oscap) 1.3.16\nCopyright\n", "", 0, false, nil
	case slices.Contains(argv, "info"):
		out, err := os.ReadFile("testdata/benchmark/" + n.fixture + "-profiles.txt")
		return string(out), "WARNING: skipped a remote file", 0, false, err
	}
	results := argv[slices.Index(argv, "--results")+1]
	if n.scan != nil {
		code, timedOut, err := n.scan(ctx, results)
		return "", "the scanner's own words", code, timedOut, err
	}
	data, err := os.ReadFile("testdata/benchmark/" + n.fixture + "-results.xml")
	if err != nil {
		return "", "", 0, false, err
	}
	return "", "", 2, false, os.WriteFile(results, data, 0o600)
}

func (n *benchNode) scans() (out []taskCommand) {
	for _, c := range n.calls {
		if slices.Contains(c.Args, "eval") {
			out = append(out, c)
		}
	}
	return out
}

func (n *benchNode) do(t *testing.T, action string, params any) wireResponse {
	t.Helper()
	var raw json.RawMessage
	if params != nil {
		raw, _ = json.Marshal(params)
	}
	h := NewHandlerWithBenchmarks(nil, "", "", noFileExists, nil, nil, nil, nil, n.b)
	return decodeWireResponse(t, h(context.Background(), requestPayload(t, "puppet", action, raw)))
}

const (
	rocky9     = "NAME=\"Rocky Linux\"\nID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\nVERSION_ID=\"9.3\"\n"
	ubuntu2404 = "ID=ubuntu\nVERSION_ID=\"24.04\"\n"
)

func TestBenchmarkProfiles(t *testing.T) {
	for _, tc := range []struct {
		name, os, content, fixture string
		noScanner                  bool
		reason, expected           string
		profile                    string
	}{
		{name: "rocky", os: rocky9, content: "ssg-rl9-ds.xml", fixture: "rocky9", expected: "ssg-rl9-ds.xml", profile: "cis_server_l1"},
		{name: "ubuntu", os: ubuntu2404, content: "ssg-ubuntu2404-ds.xml", fixture: "ubuntu2404", expected: "ssg-ubuntu2404-ds.xml", profile: "cis_level1_server"},
		{name: "no scanner", os: rocky9, content: "ssg-rl9-ds.xml", noScanner: true, reason: benchmarkNoScanner, expected: "ssg-rl9-ds.xml"},
		{name: "content for another release", os: "ID=debian\nVERSION_ID=\"13\"\n", content: "ssg-debian12-ds.xml", reason: benchmarkNoContent, expected: "ssg-debian13-ds.xml"},
		{name: "an OS there is no content for", os: "ID=arch\nVERSION_ID=1\n", reason: benchmarkUnsupportedOS},
		{name: "a system that does not say what it is", os: "", reason: benchmarkUnsupportedOS},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := newBenchNode(t, tc.os, tc.content, tc.fixture)
			n.exists[oscapBin] = !tc.noScanner
			wr := n.do(t, actionBenchmarkProfiles, nil)
			if wr.Error != "" {
				t.Fatal(wr.Error)
			}
			got := wr.Result.BenchmarkProfiles
			if got.Reason != tc.reason || filepath.Base(got.Expected) != filepath.Base(tc.expected) {
				t.Errorf("got %+v", got)
			}
			if tc.reason != "" {
				if len(n.calls) != 0 || len(got.Profiles) != 0 {
					t.Errorf("ran %v, listed %v", n.calls, got.Profiles)
				}
				if e := n.do(t, actionBenchmarkScan, benchmarkScanParams{Profile: "cis"}).Error; e == "" {
					t.Error("a scan was accepted")
				}
				return
			}
			if !slices.ContainsFunc(got.Profiles, func(p benchmarkProfile) bool { return p.Name == tc.profile && p.Title != "" }) {
				t.Errorf("profiles = %+v", got.Profiles)
			}
			if got.Scanner != "1.3.16" || got.Content.File != tc.content || len(got.Content.Digest) != 64 {
				t.Errorf("scanner %q, content %+v", got.Scanner, got.Content)
			}
		})
	}
	for id, want := range map[string]string{"rhel 8.10": "rhel8", "centos 9": "cs9", "centos 8": "centos8", "almalinux 10.1": "almalinux10", "ol 9.4": "ol9", "debian 12": "debian12", "ubuntu 22.04": "ubuntu2204", "fedora 43": "", "debian ": ""} {
		name, version, _ := strings.Cut(id, " ")
		if got := benchmarkContentName(name, version); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
	windows := NewBenchmarker(Config{TaskCacheDir: t.TempDir() + "/x"}, nil, noFileExists, "windows", nil)
	if got := decodeWireResponse(t, windows.Profiles(context.Background())); got.Result.BenchmarkProfiles.Reason != benchmarkUnsupportedOS {
		t.Errorf("windows: %+v", got)
	}
}

func TestBenchmarkScan(t *testing.T) {
	n := newBenchNode(t, rocky9, "ssg-rl9-ds.xml", "rocky9")
	if st := n.do(t, actionBenchmarkStatus, nil).Result.Benchmark; st.State != benchmarkIdle {
		t.Errorf("before any scan: %+v", st)
	}
	wr := n.do(t, actionBenchmarkScan, benchmarkScanParams{Profile: "stig"})
	if wr.Error != "" || wr.Result.Benchmark.State != benchmarkRunning {
		t.Fatalf("scan = %+v %q", wr.Result, wr.Error)
	}
	if len(n.scans()) != 0 {
		t.Error("the scan began before the reply was sent")
	}
	if e := n.do(t, actionBenchmarkScan, benchmarkScanParams{Profile: "stig"}).Error; !strings.Contains(e, "busy") {
		t.Errorf("a second scan: %q", e)
	}
	n.b.TakeAfterReply()(context.Background())
	if n.b.TakeAfterReply() != nil {
		t.Error("the scan would run twice")
	}

	st := n.do(t, actionBenchmarkStatus, nil).Result.Benchmark
	if st.State != benchmarkDone || st.Profile != "stig" || st.FinishedAt == nil {
		t.Fatalf("status = %+v", st)
	}
	r := st.Result
	want := map[string]string{
		"configure_crypto_policy": "fail", "file_permission_user_init_files_root": "fail", "accounts_umask_etc_bashrc": "fail",
		"mount_option_nodev_removable_partitions": "pass", "mount_option_noexec_removable_partitions": "pass", "mount_option_nosuid_removable_partitions": "pass",
		"encrypt_partitions": "notchecked", "security_patches_up_to_date": "notchecked",
		"aide_scan_notification": "notapplicable", "crypto_policy_not_overridden": "notapplicable",
	}
	if fmt.Sprint(r.Outcomes) != fmt.Sprint(want) {
		t.Errorf("outcomes = %v", r.Outcomes)
	}
	if r.Content.Version != "0.1.83" || r.Scanner != "1.3.16" || r.Score == nil || *r.Score < 80 || *r.Score > 81 {
		t.Errorf("result = %+v", r)
	}
	if _, err := os.Stat(n.b.path("results.xml")); !os.IsNotExist(err) {
		t.Error("the scanner's file was left behind")
	}

	rules := n.do(t, actionBenchmarkRules, benchmarkRulesParams{Digest: r.Content.Digest, Profile: "stig"})
	if rules.Error != "" || rules.Result.BenchmarkRules.Parts != 1 || len(rules.Result.BenchmarkRules.Rules) != len(want) {
		t.Fatalf("rules = %+v %q", rules.Result, rules.Error)
	}
	for _, rule := range rules.Result.BenchmarkRules.Rules {
		if want[rule.ID] == "" || rule.Title == "" || rule.Description == "" || strings.ContainsAny(rule.Title+rule.Description, "<>") {
			t.Errorf("rule = %+v", rule)
		}
		// The value comes from the profile.
		if rule.ID == "accounts_umask_etc_bashrc" && !strings.Contains(rule.Description, "umask 077") {
			t.Errorf("umask rule: %q", rule.Description)
		}
	}
	for _, p := range []benchmarkRulesParams{{Digest: "other", Profile: "stig"}, {Digest: r.Content.Digest, Profile: "cis"}, {Digest: r.Content.Digest, Profile: "stig", Part: 1}, {Digest: r.Content.Digest, Profile: "stig", Part: -1}} {
		if n.do(t, actionBenchmarkRules, p).Error == "" {
			t.Errorf("%+v was answered", p)
		}
	}
}

// The whole command is fixed here on purpose: a scan must never fix
// anything, download anything, or be told what to run.
func TestBenchmarkScan_Command(t *testing.T) {
	n := newBenchNode(t, ubuntu2404, "ssg-ubuntu2404-ds.xml", "ubuntu2404")
	for _, profile := range []string{"cis_level1_server", "stig"} {
		n.do(t, actionBenchmarkScan, benchmarkScanParams{Profile: profile})
		n.b.TakeAfterReply()(context.Background())
	}
	got := n.scans()
	if len(got) != 2 {
		t.Fatalf("%d scans", len(got))
	}
	for i, profile := range []string{"cis_level1_server", "stig"} {
		want := []string{"-n", "19", ioniceBin, "-c", "3", oscapBin, "xccdf", "eval", "--profile", benchmarkProfilePrefix + profile,
			"--results", n.b.path("results.xml"), filepath.Join(n.content, "ssg-ubuntu2404-ds.xml")}
		if got[i].Name != niceBin || !slices.Equal(got[i].Args, want) || got[i].Timeout != time.Hour || len(got[i].Env) != 0 {
			t.Errorf("ran %s %q for %s", got[i].Name, got[i].Args, got[i].Timeout)
		}
	}
	for _, c := range n.calls {
		for _, a := range c.Args {
			if strings.Contains(a, "remediat") || strings.Contains(a, "fetch") {
				t.Errorf("ran %q", c.Args)
			}
		}
	}

	before := len(n.scans())
	for _, profile := range []string{"", "nosuch", "--remediate", "cis_level1_server --remediate", "../x", "xccdf_org.ssgproject.content_profile_stig", "stig\n"} {
		if wr := n.do(t, actionBenchmarkScan, benchmarkScanParams{Profile: profile}); wr.Error == "" {
			t.Errorf("%q was accepted", profile)
		}
		if n.b.TakeAfterReply() != nil {
			t.Errorf("%q would be scanned", profile)
		}
	}
	if len(n.scans()) != before {
		t.Error("a refused profile was scanned")
	}

	// Low priority is a courtesy: a node without the tools is scanned.
	n.exists[niceBin], n.exists[ioniceBin] = false, false
	if c := n.b.scanCommand("p", "c", "r"); c.Name != oscapBin || c.Args[0] != "xccdf" {
		t.Errorf("without nice: %+v", c)
	}
}

func TestBenchmarkScan_Failures(t *testing.T) {
	for name, tc := range map[string]struct {
		scan func(context.Context, string) (int, bool, error)
		want string
	}{
		"exit 1":     {func(context.Context, string) (int, bool, error) { return 1, false, nil }, "the scanner's own words"},
		"too long":   {func(context.Context, string) (int, bool, error) { return -1, true, nil }, "had not finished after 1h"},
		"cannot run": {func(context.Context, string) (int, bool, error) { return 0, false, errors.New("no memory") }, "no memory"},
		"no results": {func(context.Context, string) (int, bool, error) { return 2, false, nil }, "could not be read"},
		"cut off results": {func(_ context.Context, f string) (int, bool, error) {
			return 2, false, os.WriteFile(f, []byte("<Benchmark><version>1</ver"), 0o600)
		}, "could not be read"},
		"nothing evaluated": {func(_ context.Context, f string) (int, bool, error) {
			return 0, false, os.WriteFile(f, []byte(`<Benchmark><TestResult><rule-result idref="a"><result>notselected</result></rule-result></TestResult></Benchmark>`), 0o600)
		}, "evaluated no rules"},
	} {
		t.Run(name, func(t *testing.T) {
			n := newBenchNode(t, rocky9, "ssg-rl9-ds.xml", "rocky9")
			n.scan = tc.scan
			n.do(t, actionBenchmarkScan, benchmarkScanParams{Profile: "stig"})
			n.b.TakeAfterReply()(context.Background())
			st := n.do(t, actionBenchmarkStatus, nil).Result.Benchmark
			if st.State != benchmarkFailed || st.Result != nil || !strings.Contains(st.Error, tc.want) {
				t.Errorf("status = %+v", st)
			}
			if wr := n.do(t, actionBenchmarkScan, benchmarkScanParams{Profile: "stig"}); wr.Error != "" {
				t.Errorf("the next scan is refused: %s", wr.Error)
			}
		})
	}
}

func TestBenchmarkScan_AgentRestarts(t *testing.T) {
	n := newBenchNode(t, rocky9, "ssg-rl9-ds.xml", "rocky9")
	ctx, cancel := context.WithCancel(context.Background())
	n.scan = func(_ context.Context, f string) (int, bool, error) {
		_ = os.WriteFile(f, []byte("half"), 0o600)
		cancel()
		return -1, false, errors.New("killed")
	}
	n.do(t, actionBenchmarkScan, benchmarkScanParams{Profile: "stig"})
	n.b.TakeAfterReply()(ctx)

	again := NewBenchmarker(Config{TaskCacheDir: filepath.Join(filepath.Dir(n.b.dir), "tasks")}, n.run, FileExists, "linux", nil)
	st := decodeWireResponse(t, again.Status(context.Background())).Result.Benchmark
	if st.State != benchmarkInterrupted || st.Profile != "stig" || !strings.Contains(st.Error, "restarted") {
		t.Errorf("status = %+v", st)
	}
	if _, err := os.Stat(again.path("results.xml")); !os.IsNotExist(err) {
		t.Error("the half-written results were left behind")
	}
}

func TestBenchmark_AgentWithoutIt(t *testing.T) {
	h := NewHandlerWithPuppetAgentUpgrades(nil, "", "", noFileExists, nil, nil, nil, nil)
	for _, action := range []string{actionBenchmarkProfiles, actionBenchmarkScan, actionBenchmarkStatus, actionBenchmarkRules} {
		if wr := decodeWireResponse(t, h(context.Background(), requestPayload(t, "puppet", action, nil))); wr.Error != fmt.Sprintf("unsupported action %q", action) {
			t.Errorf("%s: %q", action, wr.Error)
		}
	}
}

func TestSplitRules_FitsTheTransport(t *testing.T) {
	var rules []benchmarkRule
	for i := range 1500 {
		rules = append(rules, benchmarkRule{ID: fmt.Sprintf("rule_%04d", i), Description: strings.Repeat("<é>", 300), Severity: "low"})
	}
	parts := splitRules(rules, maxBenchmarkPart)
	var got []benchmarkRule
	for i, p := range parts {
		got = append(got, p...)
		if n := len(encodeResult(&responseData{BenchmarkRules: &benchmarkRulesPart{Part: i, Parts: len(parts), Rules: p}})); n > 512<<10 {
			t.Errorf("part %d is %d bytes", i, n)
		}
	}
	if len(parts) < 2 || !slices.Equal(got, rules) {
		t.Errorf("%d parts, %d rules", len(parts), len(got))
	}
	if one := splitRules(nil, 10); len(one) != 1 {
		t.Error("no rules is one empty part")
	}
	if big := splitRules(rules[:3], 1); len(big) != 3 {
		t.Errorf("rules longer than a part: %d parts", len(big))
	}
}
