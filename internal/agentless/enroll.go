package agentless

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
)

// Enrolling turns an agentless target into a node of this console
// (add-openvox-agent-migration): the console's Linux install script, with
// switch_server, is streamed over the target's SSH login and run as root,
// so a host enrolled with another Puppet server - typically PE - keeps its
// certificate, is pointed at this console's Puppet server, and gets
// node-agent-client. The job then waits for the node to connect and
// replaces the target with it.

// Limits of one enrollment.
const (
	// EnrollScriptTimeout bounds the install script: it installs
	// packages, and may wait up to five minutes for a certificate to be
	// signed.
	EnrollScriptTimeout = 20 * time.Minute
	enrollOutputLimit   = 256 << 10
	// DefaultPuppetBin is where every supported platform's agent puts
	// puppet.
	DefaultPuppetBin = "/opt/puppetlabs/bin/puppet"
)

// ReasonUnsupportedPlatform is a target's failure when it is not a Linux
// host the install script supports.
const ReasonUnsupportedPlatform = "this target's platform is not supported for enrolling: the install script supports Linux with apt-get, dnf or yum"

// EnrollResult is what running the install script on a target did.
type EnrollResult struct {
	// Certname is the node's certname as its Puppet agent reports it
	// after the script; before it, when the script failed.
	Certname string
	Output   string
	ExitCode int
	// Reason is set when the target was not enrolled, naming why.
	Reason string
}

// becomeCommand runs command as the target's run-as user, when it has one.
func becomeCommand(conn Connection, command string) string {
	if conn.RunAs == "" {
		return command
	}
	return "sudo -n -u " + quote(conn.RunAs) + " -- " + command
}

// EnrollScript runs script, the install script, on the named target and
// reads the node's certname. It never records anything about the target:
// that is the caller's, once the node has connected.
func (e *Executor) EnrollScript(ctx context.Context, name string, script []byte) EnrollResult {
	release, ok, err := e.acquire(ctx, name)
	if !ok {
		return EnrollResult{Reason: "this target is already running a task"}
	}
	if err != nil {
		return EnrollResult{Reason: "waiting for a free SSH session: " + err.Error()}
	}
	defer release()

	conn, err := e.registry.Connection(ctx, name)
	if err != nil {
		return EnrollResult{Reason: err.Error()}
	}
	if len(conn.PinnedKey) == 0 {
		return EnrollResult{Reason: (&StageError{Stage: StageHostKey, Reason: "the host key of this target has not been trusted: check it and accept its fingerprint first"}).Error()}
	}
	sess, probe, err := e.connect(ctx, conn, true)
	if err != nil {
		e.noteKey(ctx, conn, probe)
		return EnrollResult{Reason: err.Error()}
	}
	defer sess.close()

	// The platform is checked before anything runs as root.
	platform, err := sess.runFor(ctx, time.Minute,
		`[ "$(uname -s)" = Linux ] && { command -v apt-get || command -v dnf || command -v yum; } >/dev/null 2>&1`, nil, 1024, 1024)
	if err != nil {
		return EnrollResult{Reason: "could not run a command: " + redact(err.Error(), conn)}
	}
	if platform.exit != 0 {
		return EnrollResult{Reason: ReasonUnsupportedPlatform}
	}

	certname := e.certname(ctx, sess, conn)

	cmd := becomeCommand(conn, "bash -s")
	ran, err := sess.runFor(ctx, e.enrollTimeout, cmd, script, enrollOutputLimit, enrollOutputLimit)
	output := redact(strings.TrimRight(ran.stdout, "\n")+joinStderr(ran.stderr), conn)
	switch {
	case err != nil:
		return EnrollResult{Certname: certname, Output: output, ExitCode: -1, Reason: "the install script could not be run: " + redact(err.Error(), conn)}
	case ran.timedOut:
		return EnrollResult{Certname: certname, Output: output, ExitCode: -1, Reason: fmt.Sprintf("the install script did not finish within %s", e.enrollTimeout)}
	case becomeFailed(ran):
		return EnrollResult{Certname: certname, Output: output, ExitCode: ran.exit, Reason: (&StageError{Stage: StageBecome, Reason: firstLine(ran.stderr, nil)}).Error()}
	case ran.exit != 0:
		return EnrollResult{Certname: certname, Output: output, ExitCode: ran.exit, Reason: fmt.Sprintf("the install script exited with status %d", ran.exit)}
	}

	// The script installs the agent where there was none, so the certname
	// it reports now is the one the node connects with.
	if after := e.certname(ctx, sess, conn); after != "" {
		certname = after
	}
	if certname == "" {
		return EnrollResult{Output: output, Reason: "the install script finished, but the node's certname could not be read with puppet config print certname"}
	}
	return EnrollResult{Certname: certname, Output: output}
}

// certname reads the Puppet agent's certname as root, or "" when there is
// no agent yet.
func (e *Executor) certname(ctx context.Context, sess *session, conn Connection) string {
	bin := quote(e.puppetBin)
	r, err := sess.runFor(ctx, time.Minute, "if [ -x "+bin+" ]; then "+becomeCommand(conn, bin+" config print certname")+"; fi", nil, 4096, 4096)
	if err != nil || r.exit != 0 {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(r.stdout), "\n")
	return strings.TrimSpace(line)
}

func joinStderr(stderr string) string {
	stderr = strings.TrimRight(stderr, "\n")
	if stderr == "" {
		return ""
	}
	return "\n" + stderr
}

// ReplaceWithNode replaces the target with the node it was enrolled as:
// every node group that pinned the target pins certname instead, and the
// target - with its own credential - is removed. A shared credential is
// kept. It returns the ids of the groups whose pins moved.
func (s *Store) ReplaceWithNode(ctx context.Context, name, certname string) ([]int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx)

	var id int64
	err = tx.QueryRow(ctx, `SELECT id FROM agentless_targets WHERE name = $1 FOR UPDATE`, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read target: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT group_id FROM node_group_pins WHERE certname = $1 ORDER BY group_id`, name)
	if err != nil {
		return nil, fmt.Errorf("read pins: %w", err)
	}
	groups, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("read pins: %w", err)
	}
	if certname != name {
		if _, err := tx.Exec(ctx,
			`INSERT INTO node_group_pins (group_id, certname) SELECT group_id, $2 FROM node_group_pins WHERE certname = $1
			 ON CONFLICT (group_id, certname) DO NOTHING`, name, certname); err != nil {
			return nil, fmt.Errorf("pin the node: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM node_group_pins WHERE certname = $1`, name); err != nil {
			return nil, fmt.Errorf("unpin the target: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM agentless_targets WHERE id = $1`, id); err != nil {
		return nil, fmt.Errorf("delete target: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return groups, nil
}

// Enroller is what an enroll job needs of agentless targets: it checks
// them, runs the script, and replaces an enrolled target with its node.
// It satisfies internal/orchestrator's Enrollment.
type Enroller struct {
	store *Store
	exec  *Executor
	// script renders the Linux install script with switch_server.
	script func() ([]byte, error)
	// connected reports whether a node holds a connection to the node
	// transport.
	connected func(certname string) bool
	audit     func(event auditlog.Event)
	activity  func(action, actor, summary string)
	changed   func()
}

// EnrollerConfig is what an Enroller is built from. Audit, Activity and
// Changed may be nil.
type EnrollerConfig struct {
	Store     *Store
	Executor  *Executor
	Script    func() ([]byte, error)
	Connected func(certname string) bool
	Audit     func(event auditlog.Event)
	Activity  func(action, actor, summary string)
	// Changed is told a target was removed, so cached names are dropped.
	Changed func()
}

// NewEnroller builds an Enroller.
func NewEnroller(cfg EnrollerConfig) *Enroller {
	return &Enroller{store: cfg.Store, exec: cfg.Executor, script: cfg.Script, connected: cfg.Connected,
		audit: cfg.Audit, activity: cfg.Activity, changed: cfg.Changed}
}

// Untrusted returns those of names whose host key is not trusted.
func (en *Enroller) Untrusted(ctx context.Context, names []string) ([]string, error) {
	var out []string
	for _, n := range names {
		t, err := en.store.GetTargetByName(ctx, n)
		if err != nil {
			return nil, fmt.Errorf("read target %s: %w", n, err)
		}
		if t.HostKey.Pinned == "" || t.HostKey.Changed {
			out = append(out, n)
		}
	}
	return out, nil
}

// Enroll runs the install script on the named target.
func (en *Enroller) Enroll(ctx context.Context, name string) EnrollResult {
	script, err := en.script()
	if err != nil {
		return EnrollResult{Reason: "could not render the install script: " + err.Error()}
	}
	return en.exec.EnrollScript(ctx, name, script)
}

// Connected reports whether certname holds a node transport connection.
func (en *Enroller) Connected(certname string) bool {
	return en.connected != nil && en.connected(certname)
}

// Replace replaces the target with its node, and records it.
func (en *Enroller) Replace(ctx context.Context, name, certname, actor string) ([]int64, error) {
	groups, err := en.store.ReplaceWithNode(ctx, name, certname)
	if err != nil {
		return nil, err
	}
	if en.changed != nil {
		en.changed()
	}
	if en.audit != nil {
		en.audit(auditlog.Event{Action: "agentless.target.enrolled", Actor: actor, ResourceType: "agentlessTarget", ResourceID: name,
			Before: map[string]any{"target": name, "pinnedIn": groups},
			After:  map[string]any{"certname": certname, "pinnedIn": groups}})
	}
	if en.activity != nil {
		summary := fmt.Sprintf("enrolled agentless target %s as node %s", name, certname)
		if len(groups) > 0 {
			summary += fmt.Sprintf("; its pins in %d node group(s) moved to the node", len(groups))
		}
		en.activity("agentless.target.enrolled", actor, summary)
	}
	return groups, nil
}
