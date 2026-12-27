// Package runtime provides the console binary's own startup behavior:
// configuration loading, structured logging, and the health check endpoint.
package runtime

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/sealer"
)

// Config holds the console binary's startup configuration.
type Config struct {
	// Mode is the role this instance runs as (see mode.go). Unset means
	// ModeAll, which is exactly the behavior the binary had before run
	// modes existed.
	//
	// Mode decides which of the settings below are actually required:
	// see the mode-scoped required-value handling in LoadConfig.
	Mode Mode

	HTTPAddr    string
	PostgresDSN string

	OpenvoxdbURL      string
	OpenvoxdbCertFile string
	OpenvoxdbKeyFile  string
	OpenvoxdbCAFile   string

	RBACSigningKeyFile string

	// Optional: JWT signing key rotation (see internal/rbac/keys.go and
	// operations.md's rotation runbook). RBACSigningKeyID defaults to a
	// fixed value if unset, so an existing single-key deployment's
	// already-issued tokens (no kid in their header) keep verifying
	// unchanged. RBACVerificationKeysDir is unset by default (no extra
	// verification keys beyond the active signer's own).
	RBACSigningKeyID        string
	RBACVerificationKeysDir string

	// Optional: only used to bootstrap the very first admin user when the
	// users table is empty. Leaving these unset is fine - bootstrap is
	// simply skipped, matching a database that already has users.
	BootstrapAdminUsername string
	BootstrapAdminPassword string

	// Optional: OIDC login. Leaving OIDCIssuer unset disables OIDC
	// entirely - local username/password login and service tokens are
	// unaffected either way.
	OIDCIssuer        string
	OIDCClientID      string
	OIDCClientSecret  string
	OIDCRedirectURL   string
	OIDCScopes        string
	OIDCUsernameClaim string
	OIDCRoleClaim     string
	OIDCRoleMapping   string

	// Optional: code deployment. Leaving G10KBinPath unset, or both
	// ControlRepoURL and CodeSourcesPath unset, disables deploy
	// triggers - code-manager endpoints error per request rather than
	// the console failing to start, matching OIDC's "never fatal at
	// startup" posture.
	//
	// ControlRepoURL and CodeSourcesPath are the two ways to declare
	// what to deploy from, and are mutually exclusive: the first is a
	// single control repo, the second a file declaring any number of
	// them. Setting both is a startup error rather than a merge, so
	// that reading one of them always tells you the whole answer.
	G10KBinPath       string
	ControlRepoURL    string
	CodeSourcesPath   string
	CodeWebhookSecret string
	CodeDirPath       string

	// Optional: the NATS-based node transport agents connect to for
	// on-demand orchestration. Leaving NodeTransportAddr unset disables
	// it entirely - no node can ever be "connected", so triggered jobs
	// simply fail every target with "not connected" rather than the
	// console failing to start (same posture as G10K above).
	// NodeTransportAddr is what the embedded NATS server binds/listens
	// on (e.g. ":7422" - all interfaces); NodeTransportPublicAddr is the
	// "host:port" a *remote* node should dial, which can differ (e.g. a
	// bind address has no useful host part for a remote client) -
	// defaults to NodeTransportAddr, which is only correct when that
	// already names a resolvable host.
	NodeTransportAddr       string
	NodeTransportPublicAddr string
	NodeTransportCertFile   string
	NodeTransportKeyFile    string
	NodeTransportCAFile     string

	// Optional: a CRL for NodeTransportCAFile, re-read when it changes -
	// typically the console host's own Puppet agent's crl.pem, which the
	// agent keeps current. Unset, the CRL is fetched from the CA instead
	// when CAClientURL is configured; with neither, a revoked node
	// certificate can still connect.
	NodeTransportCRLFile string

	// Optional: the Puppet server address a *remote node* should enroll
	// against and run against, written into the generated install
	// script. Node-facing in the same sense as
	// NodeTransportPublicAddr above, and deliberately separate from
	// CAClientURL below: that one is this console's own client view of
	// the CA API and is routinely a loopback or container-internal
	// address, which would be actively wrong to write into a remote
	// node's puppet.conf. Leaving this unset makes the install script
	// leave a node's existing Puppet server configuration alone rather
	// than substituting a guessed address.
	PuppetServerPublicAddr string

	// Optional: certificate status reporting (internal/certstatus),
	// querying openvoxserver's own Puppet Server CA API. Leaving
	// CAClientURL unset disables it entirely - every node's certificate
	// status simply reports as "unknown" rather than the console failing
	// to start. CAClientCertFile/KeyFile must carry the pp_cli_auth
	// authorization extension (full CA admin access, not a narrower
	// read-only role - openvoxserver's own auth.conf has no such
	// narrower grant) - see operations.md's runbook for how this
	// credential is generated and why it's kept separate from every
	// other credential this project holds.
	CAClientURL      string
	CAClientCertFile string
	CAClientKeyFile  string
	CAClientCAFile   string

	// Optional: the task catalogue (internal/taskcatalog), reading
	// /puppet/v3/environments and /puppet/v3/tasks from openvoxserver.
	// PuppetServerURL is this console's own view of openvoxserver - like
	// CAClientURL, routinely a loopback or container-internal address,
	// and so deliberately separate from the node-facing
	// PuppetServerPublicAddr above. Leaving it unset disables tasks: the
	// catalogue and task runs report "not configured" rather than the
	// console failing to start.
	//
	// The credential defaults to the openvoxdb client one, not the
	// CA-client one: openvoxserver's default auth.conf lets any CA-issued
	// certificate read tasks, and the CA-client credential carries full
	// CA admin rights that reading tasks has no use for.
	PuppetServerURL      string
	PuppetServerCertFile string
	PuppetServerKeyFile  string
	PuppetServerCAFile   string

	// PuppetServerAddresses (CONSOLE_PUPPET_SERVER_ADDRESSES, optional)
	// maps a Puppet server's certname to the URL the console reaches it
	// at, as "certname=https://host:port" pairs separated by commas.
	// After a deploy the console flushes the environment cache of every
	// server that recently compiled a catalog, found by certname in
	// openvoxdb, at https://<certname>:8140 unless this map says
	// otherwise.
	PuppetServerAddresses map[string]string

	// Optional: this console's own externally-reachable base URL,
	// embedded into the agent-distribution install script so a node
	// can fetch its node-agent-client binary back from this console.
	// Defaults to "http://localhost<HTTPAddr>" - fine for local dev,
	// but a real deployment behind any proxy/DNS name should set this
	// explicitly.
	ConsoleBaseURL string

	// AgentAutoUpgrade is whether this console tells nodes whose
	// node-agent-client is older than the build it serves to upgrade
	// (CONSOLE_AGENT_AUTO_UPGRADE, default on - see design.md in
	// add-agent-auto-upgrade). Off, each node's client build is still
	// recorded and out-of-date nodes are still reported; only the
	// automatic upgrades stop. An operator can upgrade a single node
	// either way.
	AgentAutoUpgrade bool

	// MCPEnabled serves the agent endpoint at /mcp (CONSOLE_MCP_ENABLED,
	// default off - see add-agent-api). MCPRatePerMinute is the calls a
	// minute one agent token may make (CONSOLE_MCP_RATE_LIMIT, default
	// 60), per instance. AgentRequestTTL is how long a request an agent
	// made waits to be approved (CONSOLE_AGENT_REQUEST_TTL, a duration such
	// as 30m, default 1h) and AgentTokenMaxDays the longest life an agent
	// token may be issued with (CONSOLE_AGENT_TOKEN_MAX_DAYS, default 90).
	MCPEnabled        bool
	MCPRatePerMinute  int
	AgentRequestTTL   time.Duration
	AgentTokenMaxDays int

	// PreviewConcurrency is how many catalogs this instance has the Puppet
	// server compile at once for a change preview
	// (CONSOLE_PREVIEW_CONCURRENCY, default 2) - see add-change-previews.
	PreviewConcurrency int

	// Optional: per-category audit event emission level (see
	// internal/auditlog) - each defaults to "writes" (mutating actions
	// and authentication events; see configurable-audit-logging's
	// design.md) if unset, independent of the others.
	AuditNodes           auditlog.Level
	AuditClassifier      auditlog.Level
	AuditRBAC            auditlog.Level
	AuditAuth            auditlog.Level
	AuditCode            auditlog.Level
	AuditOrchestrator    auditlog.Level
	AuditVulnerabilities auditlog.Level
	AuditFindings        auditlog.Level

	// Optional: file path to emit audit events to instead of the
	// console's standard log output. Empty means stdout, alongside
	// ordinary operational logs (distinguished by category/action
	// fields, not a separate stream).
	AuditLogPath string

	// Optional: clustering. Unset means a single, unclustered instance -
	// the embedded bus opens no listener at all, exactly as before run
	// modes existed.
	//
	// ClusterAddr is this instance's own peer listener ("host:port").
	// ClusterPeers is the comma-separated list of peers to connect to.
	// ClusterLeafAddr, when set, opens a listener for edge instances
	// attaching as leaves. Only needed on the instances an enc
	// deployment is pointed at; left unset, no leaf listener is opened.
	// ClusterMode selects how this instance joins: "route" makes it a
	// full cluster peer (the core modes), "leaf" attaches it as an edge
	// subscriber that receives events without every peer needing a
	// network path back to it (enc instances, typically).
	// ClusterSecret authenticates route connections, and is required
	// whenever a peer listener is configured - an open listener would
	// put anything that can reach it on the internal event bus and in
	// reach of every managed node. ClusterLeafSecret authenticates leaf
	// connections, and must differ: an edge host holds it, and must not
	// be able to join as a full peer with it.
	//
	// The node transport is part of the same cluster (one embedded NATS
	// server carries both, in separate accounts), so there is nothing
	// separate to configure for it.
	ClusterAddr       string
	ClusterLeafAddr   string
	ClusterPeers      string
	ClusterMode       ClusterMode
	ClusterSecret     string
	ClusterLeafSecret string

	// ClusterAdvertise is the "host:port" peers should use to reach this
	// instance's route listener, when what they would discover by gossip
	// (an IP address) is not a name in this instance's certificate.
	ClusterAdvertise string

	// ClusterTLSCertFile/KeyFile/CAFile secure every peer connection
	// with mutual TLS. Default to the openvoxdb client credential above:
	// it is this console's own CA-issued identity, which every mode
	// already requires.
	ClusterTLSCertFile string
	ClusterTLSKeyFile  string
	ClusterTLSCAFile   string

	// Optional: the key sealing secrets stored in Postgres - vulnerability
	// provider credentials, today (see internal/sealer). sealer.KeySize
	// bytes, supplied base64-encoded via CONSOLE_SECRETS_KEY or, better,
	// CONSOLE_SECRETS_KEY_FILE. Unset means no provider type that needs
	// credentials can be configured; nothing else is affected.
	SecretsKey []byte
}

// LoadConfig reads configuration from environment variables via getenv,
// applying defaults where sensible and failing fast when a required value
// is missing.
//
// Any setting can be supplied from a file instead of the environment by
// setting <NAME>_FILE to a readable path - the convention Docker secrets
// (/run/secrets/...) and Kubernetes projected volumes both produce,
// letting a password or token stay out of the process environment, out
// of `docker inspect`, and out of a compose file. <NAME>_FILE wins when
// both are set, since naming a file is the more explicit instruction. A
// file that is named but cannot be read is fatal rather than silently
// falling back to the environment: a deployment that meant to read a
// secret from disk should fail loudly, not start with the value empty
// (or, worse, with a stale one from the environment).
func LoadConfig(getenv func(string) string) (Config, error) {
	var fileErr error
	env := getenv
	getenv = func(name string) string {
		path := env(name + "_FILE")
		if path == "" {
			return env(name)
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			if fileErr == nil {
				fileErr = fmt.Errorf("%s_FILE: %w", name, err)
			}
			return ""
		}
		// Trailing newlines are near-universal in secret files (editors
		// add them, `echo` adds one, Docker preserves whatever it was
		// given); a password carrying one fails authentication in a way
		// that is genuinely hard to see.
		return strings.TrimSpace(string(contents))
	}

	// Parsed before anything else is validated: an unrecognized mode has
	// to be reported as itself rather than as whichever setting that
	// mode would or would not have required.
	mode, err := ParseMode(getenv("CONSOLE_RUN_MODE"))
	if err != nil {
		return Config{}, fmt.Errorf("CONSOLE_RUN_MODE: %w", err)
	}

	cfg := Config{
		Mode: mode,

		HTTPAddr:    getenv("CONSOLE_HTTP_ADDR"),
		PostgresDSN: getenv("CONSOLE_POSTGRES_DSN"),

		OpenvoxdbURL:      getenv("CONSOLE_OPENVOXDB_URL"),
		OpenvoxdbCertFile: getenv("CONSOLE_OPENVOXDB_CERT_FILE"),
		OpenvoxdbKeyFile:  getenv("CONSOLE_OPENVOXDB_KEY_FILE"),
		OpenvoxdbCAFile:   getenv("CONSOLE_OPENVOXDB_CA_FILE"),

		RBACSigningKeyFile: getenv("CONSOLE_RBAC_SIGNING_KEY_FILE"),

		RBACSigningKeyID:        getenv("CONSOLE_RBAC_SIGNING_KEY_ID"),
		RBACVerificationKeysDir: getenv("CONSOLE_RBAC_VERIFICATION_KEYS_DIR"),

		BootstrapAdminUsername: getenv("CONSOLE_BOOTSTRAP_ADMIN_USERNAME"),
		BootstrapAdminPassword: getenv("CONSOLE_BOOTSTRAP_ADMIN_PASSWORD"),

		OIDCIssuer:        getenv("CONSOLE_OIDC_ISSUER"),
		OIDCClientID:      getenv("CONSOLE_OIDC_CLIENT_ID"),
		OIDCClientSecret:  getenv("CONSOLE_OIDC_CLIENT_SECRET"),
		OIDCRedirectURL:   getenv("CONSOLE_OIDC_REDIRECT_URL"),
		OIDCScopes:        getenv("CONSOLE_OIDC_SCOPES"),
		OIDCUsernameClaim: getenv("CONSOLE_OIDC_USERNAME_CLAIM"),
		OIDCRoleClaim:     getenv("CONSOLE_OIDC_ROLE_CLAIM"),
		OIDCRoleMapping:   getenv("CONSOLE_OIDC_ROLE_MAPPING"),

		G10KBinPath:       getenv("CONSOLE_G10K_BIN_PATH"),
		ControlRepoURL:    getenv("CONSOLE_CONTROL_REPO_URL"),
		CodeSourcesPath:   getenv("CONSOLE_CODE_SOURCES_PATH"),
		CodeWebhookSecret: getenv("CONSOLE_CODE_WEBHOOK_SECRET"),
		CodeDirPath:       getenv("CONSOLE_CODE_DIR_PATH"),

		NodeTransportAddr:       getenv("CONSOLE_NODE_TRANSPORT_ADDR"),
		NodeTransportPublicAddr: getenv("CONSOLE_NODE_TRANSPORT_PUBLIC_ADDR"),
		PuppetServerPublicAddr:  getenv("CONSOLE_PUPPET_SERVER_PUBLIC_ADDR"),
		NodeTransportCertFile:   getenv("CONSOLE_NODE_TRANSPORT_CERT_FILE"),
		NodeTransportKeyFile:    getenv("CONSOLE_NODE_TRANSPORT_KEY_FILE"),
		NodeTransportCAFile:     getenv("CONSOLE_NODE_TRANSPORT_CA_FILE"),
		NodeTransportCRLFile:    getenv("CONSOLE_NODE_TRANSPORT_CRL_FILE"),

		CAClientURL:      getenv("CONSOLE_CA_CLIENT_URL"),
		CAClientCertFile: getenv("CONSOLE_CA_CLIENT_CERT_FILE"),
		CAClientKeyFile:  getenv("CONSOLE_CA_CLIENT_KEY_FILE"),
		CAClientCAFile:   getenv("CONSOLE_CA_CLIENT_CA_FILE"),

		PuppetServerURL:      getenv("CONSOLE_PUPPET_SERVER_URL"),
		PuppetServerCertFile: getenv("CONSOLE_PUPPET_SERVER_CERT_FILE"),
		PuppetServerKeyFile:  getenv("CONSOLE_PUPPET_SERVER_KEY_FILE"),
		PuppetServerCAFile:   getenv("CONSOLE_PUPPET_SERVER_CA_FILE"),

		ConsoleBaseURL: getenv("CONSOLE_BASE_URL"),

		AuditLogPath: getenv("CONSOLE_AUDIT_LOG_PATH"),

		ClusterAddr:       getenv("CONSOLE_CLUSTER_ADDR"),
		ClusterLeafAddr:   getenv("CONSOLE_CLUSTER_LEAF_ADDR"),
		ClusterPeers:      getenv("CONSOLE_CLUSTER_PEERS"),
		ClusterSecret:     getenv("CONSOLE_CLUSTER_SECRET"),
		ClusterLeafSecret: getenv("CONSOLE_CLUSTER_LEAF_SECRET"),
		ClusterAdvertise:  getenv("CONSOLE_CLUSTER_ADVERTISE"),

		ClusterTLSCertFile: getenv("CONSOLE_CLUSTER_TLS_CERT_FILE"),
		ClusterTLSKeyFile:  getenv("CONSOLE_CLUSTER_TLS_KEY_FILE"),
		ClusterTLSCAFile:   getenv("CONSOLE_CLUSTER_TLS_CA_FILE"),
	}

	// The node transport used to cluster separately. It is now part of
	// the one cluster, and a setting that silently did nothing would
	// leave an operator believing their transport was peered.
	for _, removed := range []string{
		"CONSOLE_NODE_TRANSPORT_CLUSTER_ADDR",
		"CONSOLE_NODE_TRANSPORT_CLUSTER_PEERS",
		"CONSOLE_NODE_TRANSPORT_CLUSTER_SECRET",
	} {
		if env(removed) != "" || env(removed+"_FILE") != "" {
			return Config{}, fmt.Errorf("%s is no longer supported: the node transport now clusters with CONSOLE_CLUSTER_* - remove it", removed)
		}
	}

	addresses, err := ParsePuppetServerAddresses(getenv("CONSOLE_PUPPET_SERVER_ADDRESSES"))
	if err != nil {
		return Config{}, fmt.Errorf("CONSOLE_PUPPET_SERVER_ADDRESSES: %w", err)
	}
	cfg.PuppetServerAddresses = addresses

	clusterMode, err := ParseClusterMode(getenv("CONSOLE_CLUSTER_MODE"))
	if err != nil {
		return Config{}, fmt.Errorf("CONSOLE_CLUSTER_MODE: %w", err)
	}
	cfg.ClusterMode = clusterMode

	auditLevels := []struct {
		env   string
		dest  *auditlog.Level
		unset auditlog.Level
	}{
		{"CONSOLE_AUDIT_NODES", &cfg.AuditNodes, auditlog.LevelWrites},
		{"CONSOLE_AUDIT_CLASSIFIER", &cfg.AuditClassifier, auditlog.LevelWrites},
		{"CONSOLE_AUDIT_RBAC", &cfg.AuditRBAC, auditlog.LevelWrites},
		{"CONSOLE_AUDIT_AUTH", &cfg.AuditAuth, auditlog.LevelWrites},
		{"CONSOLE_AUDIT_CODE", &cfg.AuditCode, auditlog.LevelWrites},
		{"CONSOLE_AUDIT_ORCHESTRATOR", &cfg.AuditOrchestrator, auditlog.LevelWrites},
		{"CONSOLE_AUDIT_VULNERABILITIES", &cfg.AuditVulnerabilities, auditlog.LevelWrites},
		{"CONSOLE_AUDIT_FINDINGS", &cfg.AuditFindings, auditlog.LevelOff},
	}
	for _, a := range auditLevels {
		raw := getenv(a.env)
		if raw == "" {
			*a.dest = a.unset
			continue
		}
		level, err := auditlog.ParseLevel(raw)
		if err != nil {
			return Config{}, fmt.Errorf("%s: %w", a.env, err)
		}
		*a.dest = level
	}

	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if cfg.OIDCScopes == "" {
		cfg.OIDCScopes = "openid profile email groups"
	}
	if cfg.OIDCUsernameClaim == "" {
		cfg.OIDCUsernameClaim = "email"
	}
	if cfg.OIDCRoleClaim == "" {
		cfg.OIDCRoleClaim = "groups"
	}
	if cfg.CodeDirPath == "" {
		cfg.CodeDirPath = "openvox-code"
	}
	// On unless explicitly turned off. Anything unrecognized is refused
	// rather than read as either answer: this setting decides whether
	// software is installed on every node.
	switch strings.ToLower(getenv("CONSOLE_AGENT_AUTO_UPGRADE")) {
	case "", "true", "1", "yes", "on":
		cfg.AgentAutoUpgrade = true
	case "false", "0", "no", "off":
		cfg.AgentAutoUpgrade = false
	default:
		return Config{}, fmt.Errorf("CONSOLE_AGENT_AUTO_UPGRADE must be true or false, got %q", getenv("CONSOLE_AGENT_AUTO_UPGRADE"))
	}
	// Off unless explicitly turned on, and strict, like the setting above:
	// this decides whether the console accepts automated callers at all.
	switch strings.ToLower(getenv("CONSOLE_MCP_ENABLED")) {
	case "", "false", "0", "no", "off":
		cfg.MCPEnabled = false
	case "true", "1", "yes", "on":
		cfg.MCPEnabled = true
	default:
		return Config{}, fmt.Errorf("CONSOLE_MCP_ENABLED must be true or false, got %q", getenv("CONSOLE_MCP_ENABLED"))
	}
	if cfg.MCPRatePerMinute, err = positiveInt(getenv, "CONSOLE_MCP_RATE_LIMIT", 60); err != nil {
		return Config{}, err
	}
	if cfg.AgentTokenMaxDays, err = positiveInt(getenv, "CONSOLE_AGENT_TOKEN_MAX_DAYS", 90); err != nil {
		return Config{}, err
	}
	if cfg.PreviewConcurrency, err = positiveInt(getenv, "CONSOLE_PREVIEW_CONCURRENCY", 2); err != nil {
		return Config{}, err
	}
	cfg.AgentRequestTTL = time.Hour
	if v := getenv("CONSOLE_AGENT_REQUEST_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Minute || d > 7*24*time.Hour {
			return Config{}, fmt.Errorf("CONSOLE_AGENT_REQUEST_TTL must be a duration between 1m and 168h such as 30m, got %q", v)
		}
		cfg.AgentRequestTTL = d
	}
	if cfg.RBACSigningKeyID == "" {
		cfg.RBACSigningKeyID = DefaultSigningKeyID
	}
	if cfg.ConsoleBaseURL == "" {
		cfg.ConsoleBaseURL = "http://localhost" + cfg.HTTPAddr
	}
	if cfg.NodeTransportPublicAddr == "" {
		cfg.NodeTransportPublicAddr = cfg.NodeTransportAddr
	}
	if cfg.ClusterTLSCertFile == "" && cfg.ClusterTLSKeyFile == "" {
		cfg.ClusterTLSCertFile = cfg.OpenvoxdbCertFile
		cfg.ClusterTLSKeyFile = cfg.OpenvoxdbKeyFile
	}
	if cfg.ClusterTLSCAFile == "" {
		cfg.ClusterTLSCAFile = cfg.OpenvoxdbCAFile
	}
	if cfg.PuppetServerCertFile == "" && cfg.PuppetServerKeyFile == "" {
		cfg.PuppetServerCertFile = cfg.OpenvoxdbCertFile
		cfg.PuppetServerKeyFile = cfg.OpenvoxdbKeyFile
	}
	if cfg.PuppetServerCAFile == "" {
		cfg.PuppetServerCAFile = cfg.OpenvoxdbCAFile
	}

	// Read before the fileErr check so an unreadable
	// CONSOLE_SECRETS_KEY_FILE is reported as itself; decoded after it.
	secretsKey := getenv("CONSOLE_SECRETS_KEY")

	// Checked before the required-value loop below so an unreadable
	// secret file is reported as itself, rather than as whichever
	// setting it happened to leave empty.
	if fileErr != nil {
		return Config{}, fileErr
	}

	if secretsKey != "" {
		key, err := base64.StdEncoding.DecodeString(secretsKey)
		if err != nil {
			return Config{}, fmt.Errorf("CONSOLE_SECRETS_KEY: not valid base64: %w", err)
		}
		if len(key) != sealer.KeySize {
			return Config{}, fmt.Errorf("CONSOLE_SECRETS_KEY: must decode to %d bytes, got %d", sealer.KeySize, len(key))
		}
		cfg.SecretsKey = key
	}

	// A peer listener with no credentials would let anything that can
	// reach the port join the cluster - and through it read every
	// revocation event, publish forged ones, and dispatch to every
	// managed node. Refused at configuration time rather than defaulting
	// to open.
	if cfg.ClusterLeafAddr != "" && cfg.ClusterLeafSecret == "" {
		return Config{}, fmt.Errorf(
			"CONSOLE_CLUSTER_LEAF_SECRET is required when CONSOLE_CLUSTER_LEAF_ADDR is set: " +
				"a leaf listener without credentials would accept any connection that can reach it")
	}
	if cfg.ClusterAddr != "" && cfg.ClusterSecret == "" {
		return Config{}, fmt.Errorf(
			"CONSOLE_CLUSTER_SECRET is required when CONSOLE_CLUSTER_ADDR is set: " +
				"a peer listener without credentials would accept any connection that can reach it")
	}
	// Peers with nothing to dial from, or a listener with nobody to talk
	// to, is almost always half-finished configuration rather than an
	// intent - but only the first is actually unworkable.
	if cfg.ClusterPeers != "" {
		if cfg.EffectiveClusterMode() == ClusterModeLeaf {
			if cfg.ClusterLeafSecret == "" {
				return Config{}, fmt.Errorf(
					"CONSOLE_CLUSTER_LEAF_SECRET is required when CONSOLE_CLUSTER_MODE is leaf: " +
						"a leaf connection must authenticate")
			}
		} else if cfg.ClusterSecret == "" {
			return Config{}, fmt.Errorf(
				"CONSOLE_CLUSTER_SECRET is required when CONSOLE_CLUSTER_PEERS is set: " +
					"a peer connection must authenticate")
		}
	}
	// One secret for both would hand every edge host - the least trusted
	// place a console runs - the credential to join as a full peer.
	if cfg.ClusterLeafSecret != "" && cfg.ClusterLeafSecret == cfg.ClusterSecret {
		return Config{}, fmt.Errorf(
			"CONSOLE_CLUSTER_LEAF_SECRET must differ from CONSOLE_CLUSTER_SECRET: " +
				"an edge host holding the leaf secret must not be able to join as a full peer")
	}
	// Peer connections are always mutual TLS. The defaults above make
	// this a check that a credential exists at all, not new setup.
	if cfg.Clustered() && (cfg.ClusterTLSCertFile == "" || cfg.ClusterTLSKeyFile == "" || cfg.ClusterTLSCAFile == "") {
		return Config{}, fmt.Errorf(
			"CONSOLE_CLUSTER_TLS_CERT_FILE, CONSOLE_CLUSTER_TLS_KEY_FILE and CONSOLE_CLUSTER_TLS_CA_FILE are required when clustered " +
				"(they default to the CONSOLE_OPENVOXDB_* credential)")
	}

	// Refused rather than merged: were both honored, the same repo
	// could be declared twice with different prefixes, and reading the
	// sources file alone would not tell you what actually deploys.
	if cfg.ControlRepoURL != "" && cfg.CodeSourcesPath != "" {
		return Config{}, fmt.Errorf(
			"CONSOLE_CONTROL_REPO_URL and CONSOLE_CODE_SOURCES_PATH are mutually exclusive: " +
				"declare the single control repo in the sources file and unset CONSOLE_CONTROL_REPO_URL, or unset CONSOLE_CODE_SOURCES_PATH")
	}

	// Required configuration is mode-scoped: a mode must be given what
	// it uses, and must not be made to supply what it never touches.
	//
	// The RBAC signing key is the case that matters. Only a mode that
	// issues tokens needs it, and an enc instance is the one most likely
	// to sit somewhere less trusted - next to a compiler, outside the
	// console's own network. Requiring the signing key there would put
	// the ability to mint tokens on every such host for no reason;
	// verification needs only public keys. See the run-modes
	// capability's "Mode-scoped configuration requirements".
	required := map[string]string{
		"CONSOLE_POSTGRES_DSN":        cfg.PostgresDSN,
		"CONSOLE_OPENVOXDB_URL":       cfg.OpenvoxdbURL,
		"CONSOLE_OPENVOXDB_CERT_FILE": cfg.OpenvoxdbCertFile,
		"CONSOLE_OPENVOXDB_KEY_FILE":  cfg.OpenvoxdbKeyFile,
		"CONSOLE_OPENVOXDB_CA_FILE":   cfg.OpenvoxdbCAFile,
	}
	names := []string{
		"CONSOLE_POSTGRES_DSN",
		"CONSOLE_OPENVOXDB_URL",
		"CONSOLE_OPENVOXDB_CERT_FILE",
		"CONSOLE_OPENVOXDB_KEY_FILE",
		"CONSOLE_OPENVOXDB_CA_FILE",
	}
	if cfg.Mode.IssuesTokens() {
		required["CONSOLE_RBAC_SIGNING_KEY_FILE"] = cfg.RBACSigningKeyFile
		names = append(names, "CONSOLE_RBAC_SIGNING_KEY_FILE")
	} else {
		// A non-issuing mode holds no signing key, so its verification
		// set comes entirely from this directory. Without it the
		// instance would start and then reject every token presented to
		// it - serving 401s that look like an authentication problem
		// rather than the misconfiguration they are.
		required["CONSOLE_RBAC_VERIFICATION_KEYS_DIR"] = cfg.RBACVerificationKeysDir
		names = append(names, "CONSOLE_RBAC_VERIFICATION_KEYS_DIR")
	}
	// The orchestrator's whole purpose is terminating node connections.
	// Starting one with no listener configured would leave every
	// dispatch failing "not connected" while looking healthy - the
	// silent-misconfiguration case run modes exist to remove.
	if cfg.Mode == ModeOrchestrator {
		required["CONSOLE_NODE_TRANSPORT_ADDR"] = cfg.NodeTransportAddr
		names = append(names, "CONSOLE_NODE_TRANSPORT_ADDR")
	}
	for _, name := range names {
		if required[name] == "" {
			return Config{}, fmt.Errorf("missing required configuration: %s (run mode %q)", name, cfg.Mode)
		}
	}

	return cfg, nil
}

// positiveInt reads a setting that must be a whole number of at least one,
// or its default when unset.
func positiveInt(getenv func(string) string, name string, def int) (int, error) {
	v := getenv(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a whole number of at least 1, got %q", name, v)
	}
	return n, nil
}

// ParsePuppetServerAddresses parses CONSOLE_PUPPET_SERVER_ADDRESSES:
// "certname=https://host:port" pairs separated by commas. Empty yields
// an empty map.
func ParsePuppetServerAddresses(raw string) (map[string]string, error) {
	out := map[string]string{}
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		certname, address, ok := strings.Cut(entry, "=")
		certname, address = strings.TrimSpace(certname), strings.TrimSpace(address)
		if !ok || certname == "" || address == "" {
			return nil, fmt.Errorf("%q is not certname=https://host:port", entry)
		}
		u, err := url.Parse(address)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return nil, fmt.Errorf("%q: the address must be an https URL such as https://compile1.example.com:8140", entry)
		}
		if _, dup := out[certname]; dup {
			return nil, fmt.Errorf("%q is listed twice", certname)
		}
		out[certname] = strings.TrimRight(address, "/")
	}
	return out, nil
}
