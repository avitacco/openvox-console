package nodeagent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The Puppet agent upgrade requests (add-openvox-agent-migration).
// puppet_agent_upgrade replaces puppet-agent with openvox-agent, or
// upgrades openvox-agent, and answers at once; the work goes on with
// the client held busy, and the console follows it with
// puppet_agent_upgrade_status, which is answered even then. Named for
// the Puppet agent because agent_upgrade is this client's own upgrade.
const (
	actionPuppetAgentUpgrade       = "puppet_agent_upgrade"
	actionPuppetAgentUpgradeStatus = "puppet_agent_upgrade_status"
)

// Upgrade states, as puppet_agent_upgrade_status reports them - the
// same words as a patch run's.
const (
	agentUpgradeIdle        = "idle"
	agentUpgradeRunning     = "running"
	agentUpgradeDone        = "done"
	agentUpgradeFailed      = "failed"
	agentUpgradeInterrupted = "interrupted"
)

const (
	// disabledSuffix is added to a repository file this client turns
	// off, so an administrator can see who did it and undo it.
	disabledSuffix = ".disabled-by-openvox-console"
	// backupKeep is how long a copy of the node's Puppet SSL directory
	// and puppet.conf is kept after an upgrade.
	backupKeep = 7 * 24 * time.Hour
	// DefaultAgentUpgradeBackupDir is where those copies go: outside
	// /opt/puppetlabs, which the package being replaced owns.
	DefaultAgentUpgradeBackupDir = "/var/lib/node-agent-client/agent-upgrade"

	dpkgBin       = "/usr/bin/dpkg"
	aptCacheBin   = "/usr/bin/apt-cache"
	rpmBin        = "/usr/bin/rpm"
	systemctlBin  = "/usr/bin/systemctl"
	puppetService = "puppet"
)

// puppetAgentUpgradeParams is a puppet_agent_upgrade request. Version is
// an exact openvox-agent version; empty means the latest the
// collection's repository offers.
type puppetAgentUpgradeParams struct {
	Collection int    `json:"collection"`
	Version    string `json:"version,omitempty"`
	DryRun     bool   `json:"dry_run,omitempty"`
}

// puppetAgentUpgradeStatus is what puppet_agent_upgrade (accepted) and
// puppet_agent_upgrade_status report. The console holds a mirror of this
// shape; the JSON is the contract.
type puppetAgentUpgradeStatus struct {
	State      string     `json:"state"`
	Phase      string     `json:"phase,omitempty"`
	Manager    string     `json:"manager,omitempty"`
	DryRun     bool       `json:"dry_run,omitempty"`
	Collection int        `json:"collection,omitempty"`
	Version    string     `json:"version,omitempty"`
	StartedAt  time.Time  `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`

	// Before and After are the Puppet agent package at the start and the
	// end. Candidate is the openvox-agent version the repository offered,
	// and Downloadable whether it (with its dependencies) downloaded.
	Before       *puppetAgentPackage `json:"before,omitempty"`
	After        *puppetAgentPackage `json:"after,omitempty"`
	Candidate    string              `json:"candidate,omitempty"`
	Downloadable *bool               `json:"downloadable,omitempty"`

	// Restored lists the files copied back from the backup because the
	// package change removed or altered them.
	Restored           []string `json:"restored,omitempty"`
	ServiceBefore      string   `json:"service_before,omitempty"`
	ServiceAfter       string   `json:"service_after,omitempty"`
	CertificatePresent bool     `json:"certificate_present"`
	PuppetVersion      string   `json:"puppet_version,omitempty"`
	Backup             string   `json:"backup,omitempty"`

	ExitCode int    `json:"exit_code"`
	Output   string `json:"output,omitempty"`
	Error    string `json:"error,omitempty"`
}

// PuppetAgentUpgrader carries out Puppet agent upgrades. At most one
// runs at a time: the client is busy for the whole upgrade (and for any
// patch run), so a second request is refused before it reaches Upgrade,
// and Upgrade refuses one too.
type PuppetAgentUpgrader struct {
	runner     CommandRunner
	fileExists func(string) bool
	lookPath   func(string) (string, error)
	logger     *slog.Logger
	puppetBin  string
	stateFile  string
	backupRoot string
	osRelease  string
	aptSources string
	yumRepos   string
	// download saves url to dst.
	download func(ctx context.Context, url, dst string) error
	now      func() time.Time

	mu         sync.Mutex
	status     puppetAgentUpgradeStatus
	afterReply func(ctx context.Context)
}

// NewPuppetAgentUpgrader builds the upgrader for an agent configured
// with cfg. A state file left by an upgrade the agent's restart cut
// short is reported as interrupted rather than forgotten.
func NewPuppetAgentUpgrader(cfg Config, runner CommandRunner, fileExists func(string) bool, lookPath func(string) (string, error), logger *slog.Logger) *PuppetAgentUpgrader {
	if logger == nil {
		logger = slog.Default()
	}
	u := &PuppetAgentUpgrader{
		runner: runner, fileExists: fileExists, lookPath: lookPath, logger: logger,
		puppetBin:  aioPuppetBin,
		stateFile:  filepath.Join(filepath.Dir(cfg.TaskCacheDir), "puppet-agent-upgrade.json"),
		backupRoot: DefaultAgentUpgradeBackupDir,
		osRelease:  "/etc/os-release",
		aptSources: "/etc/apt/sources.list.d",
		yumRepos:   "/etc/yum.repos.d",
		download:   httpsDownload,
		now:        func() time.Time { return time.Now().UTC() },
	}
	u.load()
	return u
}

func (u *PuppetAgentUpgrader) load() {
	u.status = puppetAgentUpgradeStatus{State: agentUpgradeIdle}
	data, err := os.ReadFile(u.stateFile)
	if err != nil {
		return
	}
	var st puppetAgentUpgradeStatus
	if json.Unmarshal(data, &st) != nil || st.State == "" {
		return
	}
	if st.State == agentUpgradeRunning {
		st.State = agentUpgradeInterrupted
		st.Error = "the node agent restarted while this Puppet agent upgrade was in progress"
		if st.Backup != "" {
			st.Error += "; a copy of the SSL directory and puppet.conf is in " + st.Backup
		}
		now := u.now()
		st.FinishedAt = &now
	}
	u.status = st
	u.persistLocked()
}

// httpsDownload fetches a release package from the OpenVox repositories
// over verified TLS.
func httpsDownload(ctx context.Context, url, dst string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", url, resp.Status)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, io.LimitReader(resp.Body, 64<<20)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// TakeAfterReply returns, once, the upgrade to run after the reply to
// the request just handled has been sent.
func (u *PuppetAgentUpgrader) TakeAfterReply() func(ctx context.Context) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f := u.afterReply
	u.afterReply = nil
	return f
}

// Status reports the current or last upgrade.
func (u *PuppetAgentUpgrader) Status(context.Context) []byte {
	u.mu.Lock()
	st := u.status
	u.mu.Unlock()
	return encodeResult(&responseData{PuppetAgentUpgrade: &st})
}

var exactAgentVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// Upgrade validates a request and accepts it: the work starts once the
// reply has been sent.
func (u *PuppetAgentUpgrader) Upgrade(_ context.Context, params json.RawMessage) []byte {
	var req puppetAgentUpgradeParams
	if err := json.Unmarshal(params, &req); err != nil {
		return errorResponse(fmt.Sprintf("invalid Puppet agent upgrade params: %v", err))
	}
	if req.Collection != 7 && req.Collection != 8 {
		return errorResponse(fmt.Sprintf("unsupported openvox-agent collection %d: use 7 or 8", req.Collection))
	}
	if req.Version != "" {
		if !exactAgentVersion.MatchString(req.Version) {
			return errorResponse(fmt.Sprintf("invalid openvox-agent version %q", req.Version))
		}
		if versionMajor(req.Version) != req.Collection {
			return errorResponse(fmt.Sprintf("openvox-agent %s is not in collection %d", req.Version, req.Collection))
		}
	}
	manager := u.manager()
	if manager == "" {
		return errorResponse("this node has no package manager the console can upgrade the Puppet agent with (apt, dnf or yum)")
	}

	u.mu.Lock()
	if u.status.State == agentUpgradeRunning {
		u.mu.Unlock()
		return errorResponse("node-agent is busy executing another request")
	}
	u.status = puppetAgentUpgradeStatus{State: agentUpgradeRunning, Phase: "queued", Manager: manager,
		DryRun: req.DryRun, Collection: req.Collection, Version: req.Version, StartedAt: u.now()}
	u.persistLocked()
	st := u.status
	u.afterReply = func(ctx context.Context) { u.run(ctx, manager, req) }
	u.mu.Unlock()
	return encodeResult(&responseData{PuppetAgentUpgrade: &st})
}

func (u *PuppetAgentUpgrader) manager() string {
	switch {
	case u.fileExists(aptGet):
		return "apt"
	case u.fileExists(dnfBin):
		return "dnf"
	case u.fileExists(yumBin):
		return "yum"
	}
	return ""
}

func (u *PuppetAgentUpgrader) update(f func(*puppetAgentUpgradeStatus)) {
	u.mu.Lock()
	f(&u.status)
	u.persistLocked()
	u.mu.Unlock()
}

// persistLocked writes the status to the state file. A failure is only
// logged: it costs the after-a-restart report, not the upgrade.
func (u *PuppetAgentUpgrader) persistLocked() {
	if u.stateFile == "" {
		return
	}
	data, err := json.Marshal(u.status)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(u.stateFile), 0o700); err != nil {
		u.logger.Warn("could not keep Puppet agent upgrade state", "error", err)
		return
	}
	tmp := u.stateFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		u.logger.Warn("could not keep Puppet agent upgrade state", "error", err)
		return
	}
	if err := os.Rename(tmp, u.stateFile); err != nil {
		u.logger.Warn("could not keep Puppet agent upgrade state", "error", err)
	}
}

func (u *PuppetAgentUpgrader) setPhase(phase string) {
	u.update(func(s *puppetAgentUpgradeStatus) { s.Phase = phase })
}

func (u *PuppetAgentUpgrader) finish(f func(*puppetAgentUpgradeStatus)) {
	now := u.now()
	u.update(func(s *puppetAgentUpgradeStatus) {
		s.Phase, s.FinishedAt = "", &now
		f(s)
	})
}

func (u *PuppetAgentUpgrader) fail(message string, exit int, output string) {
	u.finish(func(s *puppetAgentUpgradeStatus) {
		s.State, s.Error, s.ExitCode, s.Output = agentUpgradeFailed, message, exit, tail(strings.TrimSpace(output), maxPatchOutput)
	})
}

// CleanupBackups removes copies older than backupKeep. Called when the
// client starts and after each upgrade.
func (u *PuppetAgentUpgrader) CleanupBackups() {
	entries, err := os.ReadDir(u.backupRoot)
	if err != nil {
		return
	}
	cutoff := u.now().Add(-backupKeep)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		taken, err := time.Parse(backupStamp, e.Name())
		if err != nil || !taken.Before(cutoff) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(u.backupRoot, e.Name())); err != nil {
			u.logger.Warn("could not remove an old Puppet agent upgrade backup", "dir", e.Name(), "error", err)
		}
	}
}

const backupStamp = "20060102T150405Z"

// puppetPaths are the files an upgrade must not lose.
type puppetPaths struct {
	ssldir, config, hostcert string
}

func (u *PuppetAgentUpgrader) puppetSetting(ctx context.Context, name string) string {
	stdout, _, code, err := u.runner(ctx, u.puppetBin, "config", "print", name)
	if err != nil || code != 0 {
		return ""
	}
	return strings.TrimSpace(firstLine(stdout))
}

func (u *PuppetAgentUpgrader) readPuppetPaths(ctx context.Context) (puppetPaths, error) {
	p := puppetPaths{
		ssldir:   u.puppetSetting(ctx, "ssldir"),
		config:   u.puppetSetting(ctx, "config"),
		hostcert: u.puppetSetting(ctx, "hostcert"),
	}
	if !filepath.IsAbs(p.ssldir) || !filepath.IsAbs(p.config) || !filepath.IsAbs(p.hostcert) {
		return p, errors.New("could not read the Puppet SSL directory, puppet.conf and certificate paths from `puppet config print`")
	}
	return p, nil
}

// serviceState is "enabled/active"-style: systemctl's own words for the
// Puppet agent service, or empty without systemd.
type serviceState struct{ enabled, active string }

func (s serviceState) String() string {
	if s.enabled == "" && s.active == "" {
		return ""
	}
	return s.enabled + ", " + s.active
}

func (u *PuppetAgentUpgrader) service(ctx context.Context) serviceState {
	if !u.fileExists(systemctlBin) {
		return serviceState{}
	}
	ask := func(verb string) string {
		stdout, _, _, err := u.runner(ctx, systemctlBin, verb, puppetService)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(firstLine(stdout))
	}
	return serviceState{enabled: ask("is-enabled"), active: ask("is-active")}
}

// restoreService puts the Puppet agent service back as it was. Removing
// puppet-agent stops the service on every family and, on EL, disables
// it as well (see design.md's implementation notes).
func (u *PuppetAgentUpgrader) restoreService(ctx context.Context, was serviceState) {
	if was == (serviceState{}) {
		return
	}
	now := u.service(ctx)
	if was.enabled == "enabled" && now.enabled != "enabled" {
		u.runner(ctx, systemctlBin, "enable", puppetService)
	} else if was.enabled == "disabled" && now.enabled == "enabled" {
		u.runner(ctx, systemctlBin, "disable", puppetService)
	}
	if was.active == "active" && now.active != "active" {
		u.runner(ctx, systemctlBin, "start", puppetService)
	} else if was.active != "active" && now.active == "active" {
		u.runner(ctx, systemctlBin, "stop", puppetService)
	}
}

// run carries out one upgrade, following design decision 3. It records
// progress as it goes and never panics the agent: whatever happens, the
// status ends final.
func (u *PuppetAgentUpgrader) run(ctx context.Context, manager string, req puppetAgentUpgradeParams) {
	defer u.CleanupBackups()
	probe := puppetAgentProbe{goos: "linux", runner: u.runner, lookPath: u.lookPath, puppetBin: u.puppetBin}

	u.setPhase("preparing")
	before := probe.detect(ctx)
	u.update(func(s *puppetAgentUpgradeStatus) { s.Before = &before })
	if before.Name == "" {
		u.fail("the Puppet agent on this node is "+before.Reason+", so the console cannot replace it", 0, "")
		return
	}
	paths, err := u.readPuppetPaths(ctx)
	if err != nil {
		u.fail(err.Error(), 0, "")
		return
	}
	svc := u.service(ctx)
	u.update(func(s *puppetAgentUpgradeStatus) { s.ServiceBefore = svc.String() })

	backup := ""
	if !req.DryRun {
		u.setPhase("backing_up")
		backup = filepath.Join(u.backupRoot, u.now().Format(backupStamp))
		if err := u.backUp(paths, backup); err != nil {
			u.fail("could not copy the Puppet SSL directory and puppet.conf aside, so nothing was changed: "+err.Error(), 0, "")
			return
		}
		u.update(func(s *puppetAgentUpgradeStatus) { s.Backup = backup })
	}

	u.setPhase("adding_repository")
	repos, out, err := u.switchRepositories(ctx, manager, req.Collection)
	if err != nil {
		u.revertRepositories(ctx, manager, repos)
		u.fail("could not add the openvox"+strconv.Itoa(req.Collection)+" repository: "+err.Error(), 0, out)
		return
	}

	u.setPhase("downloading")
	candidate, out, err := u.candidate(ctx, manager, req)
	if err == nil {
		var dlOut string
		dlOut, err = u.downloadOnly(ctx, manager, candidate, req.DryRun)
		out += dlOut
	}
	ok := err == nil
	u.update(func(s *puppetAgentUpgradeStatus) {
		s.Downloadable = &ok
		if candidate.version != "" {
			s.Candidate = candidate.version
		}
	})
	if err != nil {
		u.revertRepositories(ctx, manager, repos)
		u.fail("the new package could not be downloaded, so nothing was changed: "+err.Error(), 0, out)
		return
	}
	if req.DryRun {
		u.revertRepositories(ctx, manager, repos)
		u.finish(func(s *puppetAgentUpgradeStatus) {
			s.State, s.Output = agentUpgradeDone, tail(strings.TrimSpace(out), maxPatchOutput)
		})
		return
	}

	u.setPhase("installing")
	exit, out, err := u.install(ctx, manager, candidate, before)
	if err != nil {
		u.fail("the package manager could not run: "+err.Error(), exit, out)
		u.recover(ctx, paths, backup, svc)
		return
	}

	u.setPhase("restoring")
	restored, restoreErr := u.recover(ctx, paths, backup, svc)

	u.setPhase("verifying")
	after := probe.detect(ctx)
	version, verr := u.puppetVersion(ctx)
	_, certErr := os.Stat(paths.hostcert)
	svcAfter := u.service(ctx)

	u.finish(func(s *puppetAgentUpgradeStatus) {
		s.After, s.Restored, s.PuppetVersion, s.CertificatePresent = &after, restored, version, certErr == nil
		s.ServiceAfter, s.ExitCode, s.Output = svcAfter.String(), exit, tail(strings.TrimSpace(out), maxPatchOutput)
		switch {
		case exit != 0:
			s.State, s.Error = agentUpgradeFailed, fmt.Sprintf("the package manager exited with status %d", exit)
		case restoreErr != nil:
			s.State, s.Error = agentUpgradeFailed, "could not restore the Puppet SSL directory or puppet.conf from "+backup+": "+restoreErr.Error()
		case after.Name != OpenvoxAgentPackage || !matchesTarget(after, req):
			s.State, s.Error = agentUpgradeFailed, "the node does not run openvox-agent "+targetLabel(req)+" afterwards"
		case certErr != nil:
			s.State, s.Error = agentUpgradeFailed, "the node's Puppet certificate is missing afterwards; a copy is in "+backup
		case verr != nil:
			s.State, s.Error = agentUpgradeFailed, "puppet --version failed afterwards: "+verr.Error()
		default:
			s.State = agentUpgradeDone
		}
	})
}

func matchesTarget(p puppetAgentPackage, req puppetAgentUpgradeParams) bool {
	if req.Version != "" {
		return p.Version == req.Version
	}
	return p.Collection == req.Collection
}

func targetLabel(req puppetAgentUpgradeParams) string {
	if req.Version != "" {
		return req.Version
	}
	return "from collection " + strconv.Itoa(req.Collection)
}

func (u *PuppetAgentUpgrader) puppetVersion(ctx context.Context) (string, error) {
	stdout, stderr, code, err := u.runner(ctx, u.puppetBin, "--version")
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("exit status %d: %s", code, strings.TrimSpace(firstLine(stderr)))
	}
	return strings.TrimSpace(firstLine(stdout)), nil
}

// recover restores the backed-up files and the service's state.
func (u *PuppetAgentUpgrader) recover(ctx context.Context, paths puppetPaths, backup string, svc serviceState) ([]string, error) {
	restored, err := restoreBackup(paths, backup)
	u.restoreService(ctx, svc)
	return restored, err
}

// backUp copies the SSL directory and puppet.conf into dir.
func (u *PuppetAgentUpgrader) backUp(paths puppetPaths, dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := copyTree(paths.ssldir, filepath.Join(dir, "ssl")); err != nil {
		return fmt.Errorf("copy %s: %w", paths.ssldir, err)
	}
	if _, err := os.Stat(paths.config); err == nil {
		if err := copyFileMode(paths.config, filepath.Join(dir, "puppet.conf")); err != nil {
			return fmt.Errorf("copy %s: %w", paths.config, err)
		}
	}
	return nil
}

// restoreBackup copies back every backed-up file that is now missing or
// different, and lists them.
func restoreBackup(paths puppetPaths, dir string) ([]string, error) {
	var restored []string
	put := func(src, dst string) error {
		want, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if have, err := os.ReadFile(dst); err == nil && bytes.Equal(have, want) {
			return nil
		}
		if err := copyFileMode(src, dst); err != nil {
			return err
		}
		restored = append(restored, dst)
		return nil
	}
	sslBackup := filepath.Join(dir, "ssl")
	err := filepath.WalkDir(sslBackup, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(sslBackup, path)
		dst := filepath.Join(paths.ssldir, rel)
		if d.IsDir() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(dst, info.Mode().Perm())
		}
		return put(path, dst)
	})
	if err != nil {
		return restored, err
	}
	confBackup := filepath.Join(dir, "puppet.conf")
	if _, statErr := os.Stat(confBackup); statErr == nil {
		if err := os.MkdirAll(filepath.Dir(paths.config), 0o755); err != nil {
			return restored, err
		}
		err = put(confBackup, paths.config)
	}
	return restored, err
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(target, info.Mode().Perm())
		case info.Mode().IsRegular():
			return copyFileMode(path, target)
		}
		return nil // sockets, links: Puppet's ssldir holds neither
	})
}

// copyFileMode copies src over dst, keeping src's permissions, by
// writing beside dst and renaming.
func copyFileMode(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	tmp := dst + ".node-agent-tmp"
	if err := os.WriteFile(tmp, data, info.Mode().Perm()); err != nil {
		return err
	}
	if err := os.Chmod(tmp, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// repoChanges is what switchRepositories did, so it can be undone.
type repoChanges struct {
	addedRelease string   // the release package installed, if any
	disabled     []string // repository files renamed, by original path
}

// releaseRepoFile matches the repository files of Puppet's and
// OpenVox's release packages and of PE's agent repository.
var releaseRepoFile = regexp.MustCompile(`^(puppet[0-9]*(-release)?|puppet-enterprise|pe_repo|openvox([0-9]+)-release)\.(list|sources|repo)$`)

// switchRepositories adds the target collection's release package and
// renames the repository files of every other Puppet agent source.
func (u *PuppetAgentUpgrader) switchRepositories(ctx context.Context, manager string, collection int) (repoChanges, string, error) {
	var ch repoChanges
	release := fmt.Sprintf("openvox%d-release", collection)
	var out strings.Builder

	installed := false
	if manager == "apt" {
		_, _, code, err := u.runner(ctx, dpkgBin, "-s", release)
		installed = err == nil && code == 0
	} else {
		_, _, code, err := u.runner(ctx, rpmBin, "-q", release)
		installed = err == nil && code == 0
	}
	if !installed {
		url, err := u.releaseURL(manager, collection)
		if err != nil {
			return ch, "", err
		}
		var stdout, stderr string
		var code int
		if manager == "apt" {
			file, ferr := os.CreateTemp("", release+"-*.deb")
			if ferr != nil {
				return ch, "", ferr
			}
			file.Close()
			defer os.Remove(file.Name())
			if err := u.download(ctx, url, file.Name()); err != nil {
				return ch, "", fmt.Errorf("download %s: %w", url, err)
			}
			stdout, stderr, code, err = u.runner(ctx, dpkgBin, "-i", file.Name())
		} else {
			stdout, stderr, code, err = u.runner(ctx, u.yumLike(manager), "install", "-y", "-q", url)
		}
		out.WriteString(stdout + stderr)
		if err != nil {
			return ch, out.String(), err
		}
		if code != 0 {
			return ch, out.String(), fmt.Errorf("installing %s exited with status %d", url, code)
		}
		ch.addedRelease = release
	}

	dir := u.yumRepos
	if manager == "apt" {
		dir = u.aptSources
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		m := releaseRepoFile.FindStringSubmatch(e.Name())
		if m == nil || m[3] == strconv.Itoa(collection) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if err := os.Rename(path, path+disabledSuffix); err != nil {
			return ch, out.String(), fmt.Errorf("disable %s: %w", path, err)
		}
		ch.disabled = append(ch.disabled, path)
	}
	if manager == "apt" {
		stdout, stderr, code, err := u.runner(ctx, aptGet, "update", "-q")
		out.WriteString(stdout + stderr)
		if err != nil {
			return ch, out.String(), err
		}
		if code != 0 {
			return ch, out.String(), fmt.Errorf("apt-get update exited with status %d", code)
		}
	}
	return ch, out.String(), nil
}

// revertRepositories undoes switchRepositories.
func (u *PuppetAgentUpgrader) revertRepositories(ctx context.Context, manager string, ch repoChanges) {
	for _, path := range ch.disabled {
		if err := os.Rename(path+disabledSuffix, path); err != nil {
			u.logger.Warn("could not re-enable a repository", "file", path, "error", err)
		}
	}
	if ch.addedRelease != "" {
		if manager == "apt" {
			// Purged, not removed: a release package's repository list,
			// keyring and apt pin are conffiles, which dpkg -r leaves
			// behind - the repository would stay enabled.
			u.runner(ctx, dpkgBin, "-P", ch.addedRelease)
		} else {
			u.runner(ctx, rpmBin, "-e", ch.addedRelease)
		}
	}
	if manager == "apt" && (ch.addedRelease != "" || len(ch.disabled) > 0) {
		u.runner(ctx, aptGet, "update", "-q")
	}
}

func (u *PuppetAgentUpgrader) yumLike(manager string) string {
	if manager == "yum" {
		return yumBin
	}
	return dnfBin
}

// releaseURL is the openvoxN-release package for this host, by the same
// rules as the install script (internal/agentdist).
func (u *PuppetAgentUpgrader) releaseURL(manager string, collection int) (string, error) {
	id, versionID, err := readOSRelease(u.osRelease)
	if err != nil {
		return "", err
	}
	if manager == "apt" {
		return fmt.Sprintf("https://apt.voxpupuli.org/openvox%d-release-%s%s.deb", collection, id, versionID), nil
	}
	family, version := "", versionID
	switch id {
	case "rhel", "centos", "rocky", "almalinux", "ol":
		family = "el"
		version, _, _ = strings.Cut(versionID, ".")
	case "fedora":
		family = "fedora"
	case "amzn":
		family = "amazon"
	default:
		return "", fmt.Errorf("no openvox%d-release package is published for %s", collection, id)
	}
	return fmt.Sprintf("https://yum.voxpupuli.org/openvox%d-release-%s-%s.noarch.rpm", collection, family, version), nil
}

func readOSRelease(path string) (id, versionID string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"'`)
		switch k {
		case "ID":
			id = v
		case "VERSION_ID":
			versionID = v
		}
	}
	if id == "" || versionID == "" {
		return "", "", fmt.Errorf("%s names no ID and VERSION_ID", path)
	}
	return id, versionID, sc.Err()
}

// candidatePackage is the openvox-agent build to install: version is the
// upstream version, spec what the package manager is given.
type candidatePackage struct {
	version, spec string
}

// candidate asks the repository which openvox-agent builds it offers and
// picks the requested one, or the newest in the collection.
func (u *PuppetAgentUpgrader) candidate(ctx context.Context, manager string, req puppetAgentUpgradeParams) (candidatePackage, string, error) {
	var stdout, stderr string
	var code int
	var err error
	if manager == "apt" {
		stdout, stderr, code, err = u.runner(ctx, aptCacheBin, "madison", OpenvoxAgentPackage)
	} else {
		stdout, stderr, code, err = u.runner(ctx, u.yumLike(manager), "list", "--showduplicates", "-q", OpenvoxAgentPackage)
	}
	out := stdout + stderr
	if err != nil {
		return candidatePackage{}, out, err
	}
	if code != 0 && strings.TrimSpace(stdout) == "" {
		return candidatePackage{}, out, fmt.Errorf("the repository lists no %s (exit status %d)", OpenvoxAgentPackage, code)
	}
	var offered []candidatePackage
	if manager == "apt" {
		offered = parseMadison(stdout)
	} else {
		offered = parseYumList(stdout)
	}
	best := candidatePackage{}
	for _, c := range offered {
		if versionMajor(c.version) != req.Collection || (req.Version != "" && c.version != req.Version) {
			continue
		}
		if best.version == "" || compareVersions(c.version, best.version) > 0 {
			best = c
		}
	}
	if best.version == "" {
		return best, out, fmt.Errorf("the openvox%d repository offers no %s %s", req.Collection, OpenvoxAgentPackage, targetLabel(req))
	}
	return best, out, nil
}

// parseMadison reads `apt-cache madison openvox-agent`:
// "openvox-agent | 8.34.0-1+debian12 | https://... Packages".
func parseMadison(out string) []candidatePackage {
	var list []candidatePackage
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "|")
		if len(f) < 3 || strings.TrimSpace(f[0]) != OpenvoxAgentPackage {
			continue
		}
		full := strings.TrimSpace(f[1])
		list = append(list, candidatePackage{version: debUpstreamVersion(full), spec: OpenvoxAgentPackage + "=" + full})
	}
	return list
}

// parseYumList reads `dnf list --showduplicates openvox-agent`:
// "openvox-agent.x86_64   8.34.0-1.el9   openvox8".
func parseYumList(out string) []candidatePackage {
	var list []candidatePackage
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || !strings.HasPrefix(f[0], OpenvoxAgentPackage+".") {
			continue
		}
		evr := f[1]
		if i := strings.IndexByte(evr, ':'); i >= 0 {
			evr = evr[i+1:]
		}
		version, _, _ := strings.Cut(evr, "-")
		list = append(list, candidatePackage{version: version, spec: OpenvoxAgentPackage + "-" + evr})
	}
	return list
}

// compareVersions compares dotted numeric versions.
func compareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

var aptEnv = []string{"DEBIAN_FRONTEND=noninteractive", aptGet, "-y", "-q",
	"-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold"}

// downloadOnly fetches the candidate and its dependencies without
// installing anything. A dry run downloads into a scratch directory it
// removes afterwards, so it leaves nothing behind.
func (u *PuppetAgentUpgrader) downloadOnly(ctx context.Context, manager string, c candidatePackage, scratch bool) (string, error) {
	var extra []string
	if scratch {
		dir, err := os.MkdirTemp("", "openvox-agent-download-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
		if manager == "apt" {
			if err := os.MkdirAll(filepath.Join(dir, "partial"), 0o755); err != nil {
				return "", err
			}
			extra = []string{"-o", "Dir::Cache::archives=" + dir}
		} else {
			extra = []string{"--downloaddir", dir}
		}
	}
	var stdout, stderr string
	var code int
	var err error
	if manager == "apt" {
		args := append(append(append([]string{}, aptEnv...), extra...), "install", "--download-only", c.spec)
		stdout, stderr, code, err = u.runner(ctx, "/usr/bin/env", args...)
	} else {
		args := append(append([]string{"install", "-y", "-q", "--downloadonly"}, extra...), c.spec)
		stdout, stderr, code, err = u.runner(ctx, u.yumLike(manager), args...)
	}
	out := stdout + stderr
	if err != nil {
		return out, err
	}
	if code != 0 {
		return out, fmt.Errorf("the package manager exited with status %d", code)
	}
	return out, nil
}

// install installs the candidate. openvox-agent replaces puppet-agent
// in the same transaction on every platform verified (design.md); if the
// package manager refuses, puppet-agent is removed in the same
// transaction explicitly.
func (u *PuppetAgentUpgrader) install(ctx context.Context, manager string, c candidatePackage, before puppetAgentPackage) (int, string, error) {
	run := func(name string, args ...string) (int, string, error) {
		stdout, stderr, code, err := u.runner(ctx, name, args...)
		return code, stdout + stderr, err
	}
	var code int
	var out string
	var err error
	if manager == "apt" {
		code, out, err = run("/usr/bin/env", append(append([]string{}, aptEnv...), "install", c.spec)...)
	} else {
		code, out, err = run(u.yumLike(manager), "install", "-y", "-q", c.spec)
	}
	if err != nil || code == 0 || before.Name != PuppetAgentPackage {
		return code, out, err
	}
	var code2 int
	var out2 string
	if manager == "apt" {
		code2, out2, err = run("/usr/bin/env", append(append([]string{}, aptEnv...), "install", c.spec, PuppetAgentPackage+"-")...)
	} else {
		code2, out2, err = run(u.yumLike(manager), "swap", "-y", "-q", PuppetAgentPackage, c.spec)
	}
	return code2, out + "\n" + out2, err
}
