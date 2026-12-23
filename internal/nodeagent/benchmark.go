package nodeagent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The benchmark requests (add-benchmark-scans). benchmark_scan starts a
// scan and answers at once; the scan goes on in the background with the
// client held busy, and the console follows it with benchmark_status,
// which is answered even then. benchmark_rules hands over the texts of the
// last scan's rules, a part at a time.
const (
	actionBenchmarkProfiles = "benchmark_profiles"
	actionBenchmarkScan     = "benchmark_scan"
	actionBenchmarkStatus   = "benchmark_status"
	actionBenchmarkRules    = "benchmark_rules"
)

// Scan states, in the words every followed kind of work uses.
const (
	benchmarkIdle        = "idle"
	benchmarkRunning     = "running"
	benchmarkDone        = "done"
	benchmarkFailed      = "failed"
	benchmarkInterrupted = "interrupted"
)

// Why a node cannot be scanned. The console has the words for each.
const (
	benchmarkUnsupportedOS = "unsupported_os"
	benchmarkNoScanner     = "no_scanner"
	benchmarkNoContent     = "no_content"
)

const (
	oscapBin            = "/usr/bin/oscap"
	niceBin             = "/usr/bin/nice"
	ioniceBin           = "/usr/bin/ionice"
	benchmarkContentDir = "/usr/share/xml/scap/ssg/content"

	// benchmarkTimeLimit ends a scan that has not finished by then.
	benchmarkTimeLimit = time.Hour
	// benchmarkInfoLimit is for listing the profiles, which takes a
	// second.
	benchmarkInfoLimit = time.Minute
	// maxBenchmarkPart bounds one benchmark_rules answer, well under the
	// transport's message limit of 1 MB.
	maxBenchmarkPart = 256 << 10

	benchmarkProfilePrefix = "xccdf_org.ssgproject.content_profile_"
	benchmarkRulePrefix    = "xccdf_org.ssgproject.content_rule_"
)

// benchmarkProfileName is what the agent accepts as a profile before
// looking for it among those it lists.
var benchmarkProfileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,199}$`)

// benchmarkContent identifies the SCAP content a node has for its OS.
type benchmarkContent struct {
	File    string `json:"file"`
	Digest  string `json:"digest"`
	Version string `json:"version,omitempty"`
}

type benchmarkProfile struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

// benchmarkProfiles is the answer to benchmark_profiles: what this node
// can be scanned for or, in Reason, why it cannot be.
type benchmarkProfiles struct {
	Reason   string             `json:"reason,omitempty"`
	OS       string             `json:"os,omitempty"`
	Expected string             `json:"expected,omitempty"`
	Scanner  string             `json:"scanner,omitempty"`
	Content  *benchmarkContent  `json:"content,omitempty"`
	Profiles []benchmarkProfile `json:"profiles,omitempty"`
}

// benchmarkResult is a finished scan, reduced: the scanner's own file is
// many megabytes.
type benchmarkResult struct {
	Scanner string           `json:"scanner,omitempty"`
	Content benchmarkContent `json:"content"`
	// Outcomes has every rule the profile selects, by the scanner's own
	// word for its outcome.
	Outcomes map[string]string `json:"outcomes"`
	Score    *float64          `json:"score,omitempty"`
}

// benchmarkStatus is what benchmark_scan (accepted) and benchmark_status
// report. The console holds a mirror of this shape.
type benchmarkStatus struct {
	State      string           `json:"state"`
	Profile    string           `json:"profile,omitempty"`
	StartedAt  time.Time        `json:"started_at,omitzero"`
	FinishedAt *time.Time       `json:"finished_at,omitempty"`
	Error      string           `json:"error,omitempty"`
	Result     *benchmarkResult `json:"result,omitempty"`
}

// benchmarkRule is what a rule says.
type benchmarkRule struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Severity    string `json:"severity"`
	Description string `json:"description,omitempty"`
	Rationale   string `json:"rationale,omitempty"`
}

// benchmarkRulesPart is one part of the rule texts, counted from 0.
type benchmarkRulesPart struct {
	Part  int             `json:"part"`
	Parts int             `json:"parts"`
	Rules []benchmarkRule `json:"rules"`
}

// keptRules is the rule texts of the last scan, as kept on disk.
type keptRules struct {
	Digest  string          `json:"digest"`
	Profile string          `json:"profile"`
	Rules   []benchmarkRule `json:"rules"`
}

type benchmarkScanParams struct {
	Profile string `json:"profile"`
}

type benchmarkRulesParams struct {
	Digest  string `json:"digest"`
	Profile string `json:"profile"`
	Part    int    `json:"part"`
}

// BenchmarkActions answers the benchmark requests - see Benchmarker.
type BenchmarkActions interface {
	Profiles(ctx context.Context) []byte
	Scan(ctx context.Context, params json.RawMessage) []byte
	Status(ctx context.Context) []byte
	Rules(ctx context.Context, params json.RawMessage) []byte
}

// Benchmarker checks this node against the security benchmarks its
// installed SCAP content describes, with the installed OpenSCAP. It only
// evaluates: the command is fixed, never remediates and never downloads,
// and the one thing a request chooses is a profile, by a name this node
// lists itself.
type Benchmarker struct {
	runner     TaskRunner
	fileExists func(string) bool
	goos       string
	osRelease  string
	contentDir string
	dir        string
	logger     *slog.Logger

	mu         sync.Mutex
	status     benchmarkStatus
	afterReply func(ctx context.Context)
	// digest of a content file, by its path, size and time.
	digestKey, digest string
}

// NewBenchmarker builds a Benchmarker for an agent configured with cfg.
// It keeps the last scan's status and rule texts in the agent's own
// directory, so that a scan a restart cut short is reported as
// interrupted.
func NewBenchmarker(cfg Config, runner TaskRunner, fileExists func(string) bool, goos string, logger *slog.Logger) *Benchmarker {
	if logger == nil {
		logger = slog.Default()
	}
	b := &Benchmarker{
		runner: runner, fileExists: fileExists, goos: goos, osRelease: "/etc/os-release", contentDir: benchmarkContentDir,
		dir: filepath.Join(filepath.Dir(cfg.TaskCacheDir), "benchmark"), logger: logger,
		status: benchmarkStatus{State: benchmarkIdle},
	}
	b.restore()
	return b
}

func (b *Benchmarker) restore() {
	data, err := os.ReadFile(b.path("status.json"))
	if err != nil {
		return
	}
	var st benchmarkStatus
	if json.Unmarshal(data, &st) != nil || st.State == "" {
		return
	}
	if st.State == benchmarkRunning {
		st.State = benchmarkInterrupted
		st.Error = "the node agent restarted while this scan was in progress"
		_ = os.Remove(b.path("results.xml"))
	}
	b.status = st
}

func (b *Benchmarker) path(name string) string { return filepath.Join(b.dir, name) }

// keep writes one of the agent's own files. A failure to is reported to
// the caller, who decides whether it matters.
func (b *Benchmarker) keep(name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		return err
	}
	tmp := b.path(name + ".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, b.path(name))
}

func (b *Benchmarker) setStatus(st benchmarkStatus) {
	b.mu.Lock()
	b.status = st
	b.mu.Unlock()
	if err := b.keep("status.json", st); err != nil {
		b.logger.Warn("could not keep the benchmark scan's state", "error", err)
	}
}

// TakeAfterReply returns, once, the work to do after the reply to the
// request just handled has been sent: the scan itself.
func (b *Benchmarker) TakeAfterReply() func(ctx context.Context) {
	b.mu.Lock()
	defer b.mu.Unlock()
	f := b.afterReply
	b.afterReply = nil
	return f
}

// benchmarkContentName is the name the SCAP Security Guide gives the
// content for one release of an OS, or "" for an OS it is not looked for
// on. Only the node's own release counts: rules for another one would say
// nothing about this system.
func benchmarkContentName(id, version string) string {
	major, _, _ := strings.Cut(version, ".")
	if major == "" {
		return ""
	}
	switch id {
	case "rocky":
		return "rl" + major
	case "rhel", "almalinux", "ol", "debian":
		return id + major
	case "centos":
		if major == "8" {
			return "centos8"
		}
		return "cs" + major
	case "ubuntu":
		return "ubuntu" + strings.ReplaceAll(version, ".", "")
	}
	return ""
}

// contentDigest is the SHA-256 of a content file, computed again only when
// the file has changed.
func (b *Benchmarker) contentDigest(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("%s|%d|%d", file, info.Size(), info.ModTime().UnixNano())
	b.mu.Lock()
	known := b.digest
	same := b.digestKey == key
	b.mu.Unlock()
	if same {
		return known, nil
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	digest := hex.EncodeToString(h.Sum(nil))
	b.mu.Lock()
	b.digestKey, b.digest = key, digest
	b.mu.Unlock()
	return digest, nil
}

// look finds what this node can be scanned for. ids are the profiles' full
// IDs by the names the console uses.
func (b *Benchmarker) look(ctx context.Context) (found benchmarkProfiles, ids map[string]string, err error) {
	if b.goos != "linux" {
		return benchmarkProfiles{Reason: benchmarkUnsupportedOS, OS: b.goos}, nil, nil
	}
	// A system that does not say what it is has no content looked for.
	id, version, _ := readOSRelease(b.osRelease)
	found.OS = strings.TrimSpace(id + " " + version)
	content := benchmarkContentName(id, version)
	if content == "" {
		found.Reason = benchmarkUnsupportedOS
		return found, nil, nil
	}
	file := "ssg-" + content + "-ds.xml"
	found.Expected = filepath.Join(b.contentDir, file)
	if !b.fileExists(oscapBin) {
		found.Reason = benchmarkNoScanner
		return found, nil, nil
	}
	if !b.fileExists(found.Expected) {
		found.Reason = benchmarkNoContent
		return found, nil, nil
	}
	digest, err := b.contentDigest(found.Expected)
	if err != nil {
		return found, nil, fmt.Errorf("could not read the SCAP content: %w", err)
	}
	found.Content = &benchmarkContent{File: file, Digest: digest}
	if out, _, code, _, err := b.runner(ctx, taskCommand{Name: oscapBin, Args: []string{"--version"}, Dir: "/", Timeout: benchmarkInfoLimit}); err == nil && code == 0 {
		first, _, _ := strings.Cut(out, "\n")
		if i := strings.LastIndex(first, ") "); i >= 0 {
			first = first[i+2:]
		}
		found.Scanner = strings.TrimSpace(first)
	}
	out, stderr, code, timedOut, err := b.runner(ctx, taskCommand{Name: oscapBin, Args: []string{"info", "--profiles", found.Expected}, Dir: "/", Timeout: benchmarkInfoLimit})
	switch {
	case err != nil:
		return found, nil, fmt.Errorf("could not run oscap: %w", err)
	case timedOut:
		return found, nil, fmt.Errorf("oscap did not list the profiles within %s", benchmarkInfoLimit)
	case code != 0:
		return found, nil, fmt.Errorf("oscap could not read the SCAP content (status %d): %s", code, tail(strings.TrimSpace(stderr), 2000))
	}
	ids = map[string]string{}
	for line := range strings.Lines(out) {
		full, title, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok || !strings.HasPrefix(full, "xccdf_") {
			continue
		}
		short := strings.TrimPrefix(full, benchmarkProfilePrefix)
		if !benchmarkProfileName.MatchString(short) || ids[short] != "" {
			continue
		}
		ids[short] = full
		found.Profiles = append(found.Profiles, benchmarkProfile{Name: short, Title: strings.TrimSpace(title)})
	}
	return found, ids, nil
}

// Profiles reports what this node can be scanned for.
func (b *Benchmarker) Profiles(ctx context.Context) []byte {
	found, _, err := b.look(ctx)
	if err != nil {
		return errorResponse(err.Error())
	}
	return encodeResult(&responseData{BenchmarkProfiles: &found})
}

// Status reports the current or last scan.
func (b *Benchmarker) Status(context.Context) []byte {
	b.mu.Lock()
	st := b.status
	b.mu.Unlock()
	return encodeResult(&responseData{Benchmark: &st})
}

func (found benchmarkProfiles) cannot() string {
	switch found.Reason {
	case benchmarkUnsupportedOS:
		return "benchmark scans are not supported on this node's operating system"
	case benchmarkNoScanner:
		return "OpenSCAP is not installed on this node (" + oscapBin + ")"
	case benchmarkNoContent:
		return "this node has no SCAP content for its operating system (" + found.Expected + ")"
	}
	return ""
}

// Scan accepts a request to scan for a profile this node lists: the scan
// starts once the reply has been sent.
func (b *Benchmarker) Scan(ctx context.Context, params json.RawMessage) []byte {
	var req benchmarkScanParams
	if err := json.Unmarshal(params, &req); err != nil {
		return errorResponse(fmt.Sprintf("invalid benchmark params: %v", err))
	}
	if !benchmarkProfileName.MatchString(req.Profile) {
		return errorResponse(fmt.Sprintf("invalid benchmark profile %q", req.Profile))
	}
	found, ids, err := b.look(ctx)
	if err != nil {
		return errorResponse(err.Error())
	}
	if found.Reason != "" {
		return errorResponse(found.cannot())
	}
	full, ok := ids[req.Profile]
	if !ok {
		return errorResponse(fmt.Sprintf("this node's SCAP content (%s) has no profile %q", found.Content.File, req.Profile))
	}

	b.mu.Lock()
	if b.status.State == benchmarkRunning {
		b.mu.Unlock()
		return errorResponse("node-agent is busy executing another request")
	}
	st := benchmarkStatus{State: benchmarkRunning, Profile: req.Profile, StartedAt: time.Now().UTC()}
	b.status = st
	b.afterReply = func(ctx context.Context) { b.run(ctx, st, full, found) }
	b.mu.Unlock()
	if err := b.keep("status.json", st); err != nil {
		b.logger.Warn("could not keep the benchmark scan's state", "error", err)
	}
	return encodeResult(&responseData{Benchmark: &st})
}

// scanCommand is the whole of what a scan runs. Nothing in it comes from
// the console except which of the node's own profiles was chosen, and it
// must never gain --remediate or --fetch-remote-resources: a scan leaves
// the node as it was.
func (b *Benchmarker) scanCommand(profileID, contentFile, resultsFile string) taskCommand {
	var argv []string
	if b.fileExists(niceBin) {
		argv = append(argv, niceBin, "-n", "19")
	}
	if b.fileExists(ioniceBin) {
		argv = append(argv, ioniceBin, "-c", "3")
	}
	argv = append(argv, oscapBin, "xccdf", "eval", "--profile", profileID, "--results", resultsFile, contentFile)
	return taskCommand{Name: argv[0], Args: argv[1:], Dir: "/", Timeout: benchmarkTimeLimit}
}

// run carries out one scan. Whatever happens, the status ends final.
func (b *Benchmarker) run(ctx context.Context, st benchmarkStatus, profileID string, found benchmarkProfiles) {
	result, rules, err := b.evaluate(ctx, profileID, found)
	if ctx.Err() != nil {
		// The agent is stopping. The state on disk still says running,
		// which the next start reports as interrupted.
		return
	}
	if err == nil {
		err = b.keep("rules.json", keptRules{Digest: result.Content.Digest, Profile: st.Profile, Rules: rules})
	}
	now := time.Now().UTC()
	st.FinishedAt = &now
	if err != nil {
		st.State, st.Error = benchmarkFailed, err.Error()
	} else {
		st.State, st.Result = benchmarkDone, result
	}
	b.setStatus(st)
}

func (b *Benchmarker) evaluate(ctx context.Context, profileID string, found benchmarkProfiles) (*benchmarkResult, []benchmarkRule, error) {
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("could not make a place for the results: %w", err)
	}
	results := b.path("results.xml")
	_ = os.Remove(results)
	defer os.Remove(results)

	_, stderr, code, timedOut, err := b.runner(ctx, b.scanCommand(profileID, found.Expected, results))
	switch {
	case err != nil:
		return nil, nil, fmt.Errorf("oscap could not run: %w", err)
	case timedOut:
		return nil, nil, fmt.Errorf("the scan had not finished after %s and was stopped", benchmarkTimeLimit)
	// 0 is every rule passed and 2 is that some did not.
	case code != 0 && code != 2:
		return nil, nil, fmt.Errorf("oscap failed with status %d: %s", code, tail(strings.TrimSpace(stderr), 4000))
	}
	parsed, err := parseBenchmarkResults(results)
	if err != nil {
		return nil, nil, fmt.Errorf("the scanner's results could not be read: %w", err)
	}
	content := *found.Content
	content.Version = parsed.version
	return &benchmarkResult{Scanner: found.Scanner, Content: content, Outcomes: parsed.outcomes, Score: parsed.score}, parsed.rules, nil
}

// Rules hands over one part of the last scan's rule texts.
func (b *Benchmarker) Rules(_ context.Context, params json.RawMessage) []byte {
	var req benchmarkRulesParams
	if err := json.Unmarshal(params, &req); err != nil {
		return errorResponse(fmt.Sprintf("invalid benchmark params: %v", err))
	}
	var kept keptRules
	data, err := os.ReadFile(b.path("rules.json"))
	if err == nil {
		err = json.Unmarshal(data, &kept)
	}
	if err != nil || kept.Digest != req.Digest || kept.Profile != req.Profile {
		return errorResponse("this node no longer has the texts of that scan's rules")
	}
	parts := splitRules(kept.Rules, maxBenchmarkPart)
	if req.Part < 0 || req.Part >= len(parts) {
		return errorResponse(fmt.Sprintf("there is no part %d of the rules", req.Part))
	}
	return encodeResult(&responseData{BenchmarkRules: &benchmarkRulesPart{Part: req.Part, Parts: len(parts), Rules: parts[req.Part]}})
}

// splitRules cuts rules into runs whose JSON is at most limit bytes, or
// one rule if that alone is longer. There is always at least one part.
func splitRules(rules []benchmarkRule, limit int) [][]benchmarkRule {
	parts := [][]benchmarkRule{nil}
	size := 0
	for _, r := range rules {
		data, _ := json.Marshal(r)
		n := len(data) + 1
		last := len(parts) - 1
		if size+n > limit && len(parts[last]) > 0 {
			parts = append(parts, nil)
			last++
			size = 0
		}
		parts[last] = append(parts[last], r)
		size += n
	}
	return parts
}
