// Package app is the console's composition root: it builds every
// subsystem the active run mode calls for and runs them until the given
// context is canceled.
//
// It exists so that what a mode starts is decided in one place rather
// than spread through the binary's entrypoint - see the run-modes
// capability, and design.md's "A mode table, not scattered conditionals"
// in openspec/changes/add-console-run-modes.
package app

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/activity"
	"github.com/voxpupuli/enterprise-console/internal/agentapi"
	"github.com/voxpupuli/enterprise-console/internal/agentdist"
	"github.com/voxpupuli/enterprise-console/internal/agentless"
	"github.com/voxpupuli/enterprise-console/internal/agentpackage"
	"github.com/voxpupuli/enterprise-console/internal/agentrequests"
	"github.com/voxpupuli/enterprise-console/internal/agentupgrade"
	"github.com/voxpupuli/enterprise-console/internal/alerts"
	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/benchmark"
	"github.com/voxpupuli/enterprise-console/internal/certstatus"
	"github.com/voxpupuli/enterprise-console/internal/classcatalog"
	"github.com/voxpupuli/enterprise-console/internal/classifier"
	"github.com/voxpupuli/enterprise-console/internal/codemanager"
	"github.com/voxpupuli/enterprise-console/internal/codeplans"
	"github.com/voxpupuli/enterprise-console/internal/compliance"
	"github.com/voxpupuli/enterprise-console/internal/encapi"
	"github.com/voxpupuli/enterprise-console/internal/groupnodes"
	"github.com/voxpupuli/enterprise-console/internal/infracert"
	"github.com/voxpupuli/enterprise-console/internal/initialrun"
	"github.com/voxpupuli/enterprise-console/internal/inventory"
	"github.com/voxpupuli/enterprise-console/internal/leases"
	"github.com/voxpupuli/enterprise-console/internal/messaging"
	"github.com/voxpupuli/enterprise-console/internal/nodeconnectivity"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/nodetransport"
	"github.com/voxpupuli/enterprise-console/internal/openvoxdb"
	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
	"github.com/voxpupuli/enterprise-console/internal/packageinventory"
	"github.com/voxpupuli/enterprise-console/internal/patchinventory"
	"github.com/voxpupuli/enterprise-console/internal/peimport"
	"github.com/voxpupuli/enterprise-console/internal/persistence"
	"github.com/voxpupuli/enterprise-console/internal/plans"
	"github.com/voxpupuli/enterprise-console/internal/preview"
	"github.com/voxpupuli/enterprise-console/internal/rbac"
	"github.com/voxpupuli/enterprise-console/internal/reporting"
	"github.com/voxpupuli/enterprise-console/internal/runtime"
	"github.com/voxpupuli/enterprise-console/internal/scheduler"
	"github.com/voxpupuli/enterprise-console/internal/sealer"
	"github.com/voxpupuli/enterprise-console/internal/stackstatus"
	"github.com/voxpupuli/enterprise-console/internal/taskcatalog"
	"github.com/voxpupuli/enterprise-console/internal/vulnerability"
	"github.com/voxpupuli/enterprise-console/internal/vulnerability/osv"
	"github.com/voxpupuli/enterprise-console/internal/vulnerability/tenable"
	"github.com/voxpupuli/enterprise-console/internal/web"
	"github.com/voxpupuli/enterprise-console/internal/windows"
)

// allPermissions is granted to the bootstrap admin role - see
// bootstrapAdmin. Every other role is configured by an admin afterward.
var allPermissions = []string{"nodes:read", "nodes:certs:manage", "nodes:manage", "classifier:read", "classifier:write", "enc:read", "rbac:admin", "activity:read", "status:read", "code:deploy", "code:read", "orchestrator:read", "orchestrator:run", "vulnerabilities:read", "vulnerabilities:manage", "agentless:manage", "agent-requests:read", "agent-requests:approve", windows.ManagePermission, windows.OverridePermission, preview.Permission, benchmark.ReadPermission, benchmark.ManagePermission}

// Run builds and starts the subsystems the configured run mode calls
// for, and blocks until ctx is canceled or a subsystem fails.
//
// Startup failures are returned rather than exiting the process, so that
// every deferred shutdown below actually runs and so a test can start an
// instance without taking the test binary down with it.
func Run(ctx context.Context, cfg runtime.Config, logger *slog.Logger) error {
	// Resolved first: everything below consults it to decide whether to
	// build and start a given subsystem at all.
	surface, err := surfaceFor(cfg.Mode)
	if err != nil {
		return err
	}

	// caClient is nil when CONSOLE_CA_CLIENT_URL is unset - certificate
	// status then simply reports "unknown" for every node, rather than
	// the console failing to start (same posture as node transport
	// below). See operations.md for why this credential is unusually
	// privileged and kept in its own config/package.
	//
	// Built before the embedded server because the node listener, when
	// there is one, fetches the CA's CRL through it.
	var caHTTPClient *certstatus.Client
	if cfg.CAClientURL != "" {
		client, err := certstatus.New(certstatus.Config{
			URL:      cfg.CAClientURL,
			CertFile: cfg.CAClientCertFile,
			KeyFile:  cfg.CAClientKeyFile,
			CAFile:   cfg.CAClientCAFile,
		})
		if err != nil {
			// Degrade, don't die. Certificate reporting is optional and
			// already has a defined "off" state - every node reports
			// status "unknown" - so an unreadable or missing credential
			// must not take down classification, orchestration and the
			// dashboards with it. Exiting here also produced a crash
			// loop that hid the real cause behind restart spam.
			logger.Error("failed to initialize certificate status client; "+
				"certificate status reporting is disabled", "error", err)
		} else {
			caHTTPClient = client
		}
	} else {
		logger.Warn("CONSOLE_CA_CLIENT_URL not set; certificate status reporting is disabled")
	}

	// The task catalogue. A nil client is its "off" state - every
	// catalogue request and task run answers "not configured" - so, as
	// with certificate status above, a bad credential degrades tasks
	// rather than taking the console down.
	var taskCatalog *taskcatalog.Client
	var taskCatalogErr error
	if cfg.PuppetServerURL != "" {
		client, err := taskcatalog.New(taskcatalog.Config{
			URL:      cfg.PuppetServerURL,
			CertFile: cfg.PuppetServerCertFile,
			KeyFile:  cfg.PuppetServerKeyFile,
			CAFile:   cfg.PuppetServerCAFile,
		})
		if err != nil {
			logger.Error("failed to initialize the task catalogue client; tasks are disabled", "error", err)
			taskCatalogErr = err
		} else {
			taskCatalog = client
		}
	} else {
		logger.Warn("CONSOLE_PUPPET_SERVER_URL not set; tasks and class discovery are disabled")
	}

	// The classes each environment's code defines, read over the same
	// connection. With no connection every request answers "not
	// configured" and node groups fall back to typed class names.
	classCatalog := classcatalog.New(taskCatalog)

	// The initial-run trigger needs the dispatcher, the dispatcher needs
	// the bus, and the node listener - where connect notifications come
	// from - has to exist before the bus does, since nats-server fixes
	// its listeners at start. So the observer is wired now and filled in
	// below, once the trigger exists. Atomic because a node can connect
	// the moment the listener binds, which is before that assignment. A
	// node that connects inside that window misses its automatic run,
	// which the design already tolerates (see design.md's Risks).
	var initialRunTrigger atomic.Pointer[initialrun.Trigger]
	// The same arrangement, for the same reason: the coordinator that
	// reads each connecting node's client build needs the dispatcher.
	var agentUpgradeNotify atomic.Pointer[agentupgrade.Coordinator]

	// nodeListener is nil when this mode terminates no node connections,
	// or CONSOLE_NODE_TRANSPORT_ADDR is unset. Dispatch still works
	// either way (see the dispatcher below): it reaches nodes connected
	// to whichever instances do have a listener, and reports "not
	// connected" when none does.
	var nodeListener *nodetransport.Listener
	if surface.HasListener(listenerNodeTransport) {
		if cfg.NodeTransportAddr == "" {
			logger.Warn("CONSOLE_NODE_TRANSPORT_ADDR not set; node-agent connections are disabled on this instance")
		} else {
			transportCfg := nodetransport.Config{
				ListenAddr: cfg.NodeTransportAddr,
				CertFile:   cfg.NodeTransportCertFile,
				KeyFile:    cfg.NodeTransportKeyFile,
				CAFile:     cfg.NodeTransportCAFile,
				CRLFile:    cfg.NodeTransportCRLFile,
				OnNodeConnect: func(certname string) {
					if t := initialRunTrigger.Load(); t != nil {
						t.Notify(certname)
					}
					if c := agentUpgradeNotify.Load(); c != nil {
						c.Notify(certname)
					}
				},
				Logger: logger,
			}
			if cfg.NodeTransportCRLFile == "" && caHTTPClient != nil {
				transportCfg.FetchCRL = caHTTPClient.CRL
			}
			nodeListener, err = nodetransport.NewListener(transportCfg)
			if err != nil {
				return fmt.Errorf("failed to initialize node transport: %w", err)
			}
		}
	}

	// Embedded NATS has no external dependency to fail on; a startup
	// failure here is unexpected and fatal.
	//
	// With no peers and no node listener this is exactly what it always
	// was: an in-process server with no listener. Peers turn it into one
	// member of a cluster, which is what carries revocation events and
	// node dispatches between instances.
	busCfg := messaging.Config{
		ListenAddr:     cfg.ClusterAddr,
		LeafListenAddr: cfg.ClusterLeafAddr,
		Peers:          cfg.PeerList(),
		Leaf:           cfg.EffectiveClusterMode() == runtime.ClusterModeLeaf,
		Secret:         cfg.ClusterSecret,
		LeafSecret:     cfg.ClusterLeafSecret,
		Advertise:      cfg.ClusterAdvertise,
		Logger:         logger,
	}
	if cfg.Clustered() {
		busCfg.TLS = &messaging.PeerTLS{
			CertFile: cfg.ClusterTLSCertFile,
			KeyFile:  cfg.ClusterTLSKeyFile,
			CAFile:   cfg.ClusterTLSCAFile,
		}
	}
	if nodeListener != nil {
		busCfg.Nodes = nodeListener.NodeListener()
	}
	bus, err := messaging.StartWith(busCfg)
	if err != nil {
		return fmt.Errorf("failed to start embedded NATS server: %w", err)
	}
	defer bus.Close()

	// A deploy can add, remove or change classes, so every instance
	// forgets how fresh its classes are when one completes. Fan-out, not
	// a queue group: each instance holds its own copy.
	if _, err := codemanager.SubscribeDeployed(bus, func(codemanager.DeployedEvent) {
		classCatalog.ExpireAll()
	}); err != nil {
		return fmt.Errorf("failed to subscribe class discovery to code deploys: %w", err)
	}
	if cfg.Clustered() {
		logger.Info("cluster joined",
			"mode", cfg.EffectiveClusterMode(), "listen", bus.ClusterAddr(),
			"leaf", bus.LeafAddr(), "peers", cfg.PeerList())
	}
	if nodeListener != nil {
		if err := nodeListener.Start(bus); err != nil {
			return fmt.Errorf("failed to start node transport: %w", err)
		}
		defer nodeListener.Close()
		logger.Info("node transport ready", "addr", nodeListener.Addr())
	}

	// Announces a revocation made through the console to every
	// instance, so each drops the node's connections at once rather than
	// at the next CRL refresh.
	var caClient nodeconnectivity.CertStatusClient
	if caHTTPClient != nil {
		caClient = revocationAnnouncingClient{CertStatusClient: caHTTPClient, bus: bus, logger: logger}
	}

	db, err := persistence.Connect(context.Background(), cfg.PostgresDSN)
	if err != nil {
		return fmt.Errorf("failed to create postgres connection pool: %w", err)
	}
	defer db.Close()

	// Postgres may legitimately be unreachable at startup (see
	// service-runtime spec); log it and keep running. The health check
	// endpoint reports live status on every request.
	migrationsOK := true
	if err := persistence.Migrate(cfg.PostgresDSN); err != nil {
		logger.Warn("could not apply database migrations at startup; will keep running and retry is manual", "error", err)
		migrationsOK = false
	} else {
		logger.Info("database migrations up to date")
	}

	webHandler, err := web.Handler()
	if err != nil {
		return fmt.Errorf("failed to initialize embedded frontend handler: %w", err)
	}

	openvoxdbClient, err := openvoxdb.NewClient(cfg.OpenvoxdbURL, cfg.OpenvoxdbCertFile, cfg.OpenvoxdbKeyFile, cfg.OpenvoxdbCAFile)
	if err != nil {
		return fmt.Errorf("failed to initialize openvoxdb client: %w", err)
	}

	classifierStore := classifier.NewStore(db.Pool)

	// Every mode records activity - a classification change on a web
	// instance must be recorded - each event written once, directly, by
	// the instance where it happened.
	activityStore := activity.NewStore(db.Pool)
	classifierActivityPublisher := activity.NewPublisher(activityStore, logger, "classifier")
	rbacActivityPublisher := activity.NewPublisher(activityStore, logger, "rbac")
	codemanagerActivityPublisher := activity.NewPublisher(activityStore, logger, "codemanager")

	// actorFromRequest extracts the acting user's identity from a
	// request's verified claims - shared by recordActivity below and
	// codemanager's own "triggered by" tracking, so neither package
	// needs to import internal/rbac itself.
	actorFromRequest := func(r *http.Request) string {
		if claims, ok := rbac.ClaimsFromContext(r.Context()); ok {
			return claims.Subject
		}
		return "system"
	}

	// recordActivity publishes under the given publisher's fixed
	// category - see design.md's "injected closure, mirroring
	// authorize" decision: classifier, rbac, and codemanager never
	// import internal/activity themselves.
	recordActivity := func(pub *activity.Publisher) func(r *http.Request, action, summary string) {
		return func(r *http.Request, action, summary string) {
			pub.Publish(action, actorFromRequest(r), summary)
		}
	}

	// Audit event emission (configurable-audit-logging) - a synchronous,
	// separate path from the activity feed above (see that change's
	// design.md for why). auditWrite/auditRead build category-bound
	// closures the same shape as recordActivity, so consuming packages
	// never hold the *auditlog.Emitter itself.
	auditEmitter := auditlog.NewEmitter(auditlog.Config{
		auditlog.CategoryNodes:           cfg.AuditNodes,
		auditlog.CategoryClassifier:      cfg.AuditClassifier,
		auditlog.CategoryRBAC:            cfg.AuditRBAC,
		auditlog.CategoryAuth:            cfg.AuditAuth,
		auditlog.CategoryCode:            cfg.AuditCode,
		auditlog.CategoryOrchestrator:    cfg.AuditOrchestrator,
		auditlog.CategoryVulnerabilities: cfg.AuditVulnerabilities,
		auditlog.CategoryFindings:        cfg.AuditFindings,
	}, runtime.NewLogger(openAuditOutput(logger, cfg.AuditLogPath)))
	auditWrite := func(category auditlog.Category) func(r *http.Request, event auditlog.Event) {
		return func(r *http.Request, event auditlog.Event) {
			event.Actor = actorFromRequest(r)
			auditEmitter.Write(category, event)
		}
	}
	auditRead := func(category auditlog.Category) func(r *http.Request, event auditlog.Event) {
		return func(r *http.Request, event auditlog.Event) {
			event.Actor = actorFromRequest(r)
			auditEmitter.Read(category, event)
		}
	}
	// AuthService/OIDCService/orchestrator.Dispatcher have no *http.Request
	// in scope (login establishes the identity itself; a job's trigger/
	// completion audit fires well outside any request's lifetime - see
	// AuditRecorder) - they record the actor themselves, so these
	// closures take a plain auditlog.Event.
	auditWriteNoRequest := func(category auditlog.Category) func(auditlog.Event) {
		return func(event auditlog.Event) {
			auditEmitter.Write(category, event)
		}
	}
	auditWriteAuthNoRequest := auditWriteNoRequest(auditlog.CategoryAuth)

	// The signing key is read only by a mode that issues tokens. Every
	// other mode verifies with public keys alone, and never opens the
	// private key at all - see the run-modes capability's "An unused
	// credential is not loaded".
	var signingKey *ecdsa.PrivateKey
	if cfg.Mode.IssuesTokens() {
		signingKey, err = rbac.LoadSigningKey(cfg.RBACSigningKeyFile)
		if err != nil {
			return fmt.Errorf("failed to load RBAC signing key: %w", err)
		}
	}
	verificationKeys, err := rbac.LoadVerificationKeys(cfg.RBACVerificationKeysDir)
	if err != nil {
		return fmt.Errorf("failed to load RBAC verification keys: %w", err)
	}
	// The active signer's own key is always in the verification set,
	// regardless of whether it's also present (e.g. symlinked) under
	// RBACVerificationKeysDir - a token it just issued must always verify.
	//
	// A non-issuing mode has no signer of its own, so its verification
	// set comes entirely from RBACVerificationKeysDir - which LoadConfig
	// requires for exactly that reason.
	if signingKey != nil {
		verificationKeys[cfg.RBACSigningKeyID] = &signingKey.PublicKey
	}
	rbacStore := rbac.NewStore(db.Pool)
	revoker := rbac.NewRevoker(bus, rbacStore)
	if migrationsOK {
		if err := revoker.Start(context.Background()); err != nil {
			return fmt.Errorf("failed to start token revocation tracking: %w", err)
		}
		// The bus delivers a revocation at most once; this catches one
		// it lost.
		go revoker.Run(ctx, func(err error) {
			logger.Warn("failed to re-read token revocations; will retry", "error", err)
		})
	}
	verifier := rbac.NewVerifier(verificationKeys, cfg.RBACSigningKeyID, revoker)

	// Everything from here to rbacHandlers exists only to issue and
	// manage tokens, which is the rbac route group's job. A mode without
	// that group leaves these nil; its route builder is never invoked.
	var rbacHandlers *rbac.Handlers
	if surface.HasRoute(routeRBAC) {
		issuer := rbac.NewIssuer(signingKey, cfg.RBACSigningKeyID)
		authService := rbac.NewAuthService(rbacStore, issuer, verifier, revoker, auditWriteAuthNoRequest)
		authService.SetActivityRecorder(func(action, actor, summary string) {
			rbacActivityPublisher.Publish(action, actor, summary)
		})
		oidcService := rbac.NewOIDCService(context.Background(), logger, rbacStore, issuer, rbac.OIDCConfig{
			Issuer:        cfg.OIDCIssuer,
			ClientID:      cfg.OIDCClientID,
			ClientSecret:  cfg.OIDCClientSecret,
			RedirectURL:   cfg.OIDCRedirectURL,
			Scopes:        cfg.OIDCScopes,
			UsernameClaim: cfg.OIDCUsernameClaim,
			RoleClaim:     cfg.OIDCRoleClaim,
			RoleMapping:   cfg.OIDCRoleMapping,
		}, func(action, summary string) {
			rbacActivityPublisher.Publish(action, "system", summary)
		}, auditWriteAuthNoRequest)
		rbacHandlers = rbac.NewHandlers(
			authService, rbacStore, verifier, revoker, issuer, oidcService, recordActivity(rbacActivityPublisher),
			auditWrite(auditlog.CategoryAuth), auditWrite(auditlog.CategoryRBAC), auditRead(auditlog.CategoryRBAC),
		)
		rbacHandlers.SetAgentTokenMaxLife(time.Duration(cfg.AgentTokenMaxDays) * 24 * time.Hour)
	}

	codemanagerStore := codemanager.NewStore(db.Pool)
	// A malformed sources file IS fatal, unlike an absent one: the
	// operator asked for those repos, and starting with code deployment
	// quietly inactive would look exactly like a working console until
	// the first push failed to deploy. LoadConfig has already refused
	// the case where both forms are set, so at most one branch applies.
	codeSources, err := loadCodeSources(cfg)
	if err != nil {
		return fmt.Errorf("invalid code source configuration: %w", err)
	}
	codemanagerDeployer := codemanager.NewDeployer(codemanager.Config{
		G10KBinPath: cfg.G10KBinPath,
		Sources:     codeSources,
		CodeDirPath: cfg.CodeDirPath,
	})
	codemanagerHandlers := codemanager.NewHandlers(
		codemanagerDeployer, codemanagerStore, bus, cfg.CodeWebhookSecret, logger,
		recordActivity(codemanagerActivityPublisher), actorFromRequest,
		auditWrite(auditlog.CategoryCode), auditRead(auditlog.CategoryCode),
	)

	orchestratorStore := orchestrator.NewStore(db.Pool)

	// Every instance can dispatch - see nodetransport.Dispatcher.
	dispatcherTransport, err := nodetransport.NewDispatcher(bus)
	if err != nil {
		return fmt.Errorf("failed to start node dispatcher: %w", err)
	}
	defer dispatcherTransport.Close()
	var transport orchestrator.Transport = dispatcherTransport

	// The secrets key seals stored credentials: vulnerability providers'
	// and, since add-agentless-ssh-targets, SSH logins. Read here because
	// the orchestrator below routes to agentless targets.
	var secretsSealer *sealer.Sealer
	if cfg.SecretsKey != nil {
		secretsSealer, err = sealer.New(cfg.SecretsKey)
		if err != nil {
			return fmt.Errorf("invalid CONSOLE_SECRETS_KEY_FILE: %w", err)
		}
	}

	// Agentless SSH targets (add-agentless-ssh-targets): a host with no
	// node agent is reached over SSH. The orchestrator's dispatcher sends a
	// task to the executor for such a target and to the node transport for
	// every other node, so nothing else need know the difference.
	agentlessStore := agentless.NewStore(db.Pool, secretsSealer)
	agentlessDirectory := agentless.NewDirectory(agentlessStore, logger)
	agentlessExecutor := agentless.NewExecutor(agentlessStore, taskCatalog)
	routedTransport := orchestrator.NewRoutedTransport(transport, agentlessExecutor, agentlessDirectory.Has)

	orchestratorActivityPublisher := activity.NewPublisher(activityStore, logger, "orchestrator")
	dispatcher := orchestrator.NewDispatcher(orchestratorStore, routedTransport, logger)
	dispatcher.SetReportCorrelator(orchestrator.NewReportCorrelator(orchestratorStore, openvoxdbClient, logger))
	dispatcher.SetActivityRecorder(func(action, actor, summary string) {
		orchestratorActivityPublisher.Publish(action, actor, summary)
	})
	dispatcher.SetAuditRecorder(auditWriteNoRequest(auditlog.CategoryOrchestrator))
	patchCoordinator := orchestrator.NewPatchCoordinator(orchestratorStore, transport, logger)
	patchCoordinator.SetActivityRecorder(func(action, actor, summary string) {
		orchestratorActivityPublisher.Publish(action, actor, summary)
	})
	patchCoordinator.SetAuditRecorder(auditWriteNoRequest(auditlog.CategoryOrchestrator))
	orchestratorHandlers := orchestrator.NewHandlers(orchestratorStore, dispatcher, actorFromRequest, auditRead(auditlog.CategoryOrchestrator))
	orchestratorHandlers.SetTaskCatalog(taskCatalog)
	orchestratorHandlers.SetAgentless(agentlessDirectory.Among)
	if taskCatalog != nil {
		orchestratorHandlers.SetEnvironments(taskCatalog)
	}
	orchestratorHandlers.SetReportEnvironments(openvoxdbClient.ReportEnvironments)

	// A node that enrolls and connects has nothing in openvoxdb until it
	// runs, so the console would show it as an empty row until its own
	// scheduled run came around. Dispatch that first run for it. Inert
	// without a node listener, since there would be no connections to
	// observe. The job is recorded and audited like any other.
	//
	// Constructed here but NOT started: its queue accepts notifications
	// immediately, so a node connecting during the rest of startup is
	// buffered rather than dropped, while no dispatch happens until the
	// workers start below - after dispatcher.Run, which is the only
	// consumer of the dispatcher's unbuffered outcomes channel. A
	// dispatch before that blocks with nobody receiving, leaving its job
	// stuck at "running".
	var initialRunTriggerImpl *initialrun.Trigger
	if nodeListener != nil {
		initialRunTriggerImpl = initialrun.NewTrigger(
			initialrun.NewStore(db.Pool),
			func(ctx context.Context, certname string) (bool, error) {
				_, err := openvoxdbClient.NodeByCertname(ctx, certname)
				switch {
				case errors.Is(err, openvoxdb.ErrNodeNotFound):
					return false, nil
				case err != nil:
					return false, err
				default:
					return true, nil
				}
			},
			func(ctx context.Context, certname string) error {
				job, err := orchestratorStore.CreateJob(ctx, orchestrator.JobKindRun, "", "", nil,
					[]string{certname}, initialrun.TriggeredBy)
				if err != nil {
					return err
				}
				dispatcher.DispatchRun(ctx, job)
				return nil
			},
			logger,
		)
		initialRunTrigger.Store(initialRunTriggerImpl)
	}

	// Records which node-agent-client build each node runs and upgrades
	// the ones older than the build this console embeds. Built on every
	// instance, because any instance can serve the node list and an
	// operator's upgrade request (dispatch reaches nodes wherever they
	// are connected); the automatic side only runs where the worker
	// does, which is where the node connections are.
	agentCatalog := agentdist.LoadCatalog()
	var connectedNodes func() []string
	if nodeListener != nil {
		registry := nodeListener.Registry()
		connectedNodes = func() []string {
			known := registry.KnownCertnames()
			connected := known[:0]
			for _, certname := range known {
				if registry.Lookup(certname) {
					connected = append(connected, certname)
				}
			}
			return connected
		}
	}
	// Which Puppet agent package each node runs is read from the same
	// status the client upgrades read on connect (add-openvox-agent-migration).
	agentPackages := agentpackage.NewStore(db.Pool)
	agentUpgrades := agentupgrade.NewCoordinator(agentupgrade.Config{
		OnStatus:    agentpackage.StatusRecorder(agentPackages, logger),
		Store:       agentupgrade.NewStore(db.Pool),
		Transport:   dispatcherTransport,
		Catalog:     agentCatalog,
		Connected:   connectedNodes,
		BaseURL:     cfg.ConsoleBaseURL,
		AutoUpgrade: cfg.AgentAutoUpgrade,
		Logger:      logger,
	})
	agentUpgradeHandlers := agentupgrade.NewHandlers(agentUpgrades, auditWrite(auditlog.CategoryNodes), logger)
	puppetAgentHandlers := agentpackage.NewHandlers(agentpackage.Config{
		Store: agentPackages,
		KnownNodes: func(ctx context.Context) ([]string, error) {
			nodes, err := openvoxdbClient.Nodes(ctx)
			if err != nil {
				return nil, err
			}
			names := make([]string, 0, len(nodes))
			for _, n := range nodes {
				names = append(names, n.Certname)
			}
			return names, nil
		},
		Audit:    auditWrite(auditlog.CategoryNodes),
		Activity: recordActivity(orchestratorActivityPublisher),
		Actor:    actorFromRequest,
		Logger:   logger,
	})
	// Its table comes from migrations; without them every connect would
	// only log a failure.
	runAgentUpgrades := nodeListener != nil && migrationsOK && surface.HasWorker(workerAgentUpgrade)
	if runAgentUpgrades {
		if !agentCatalog.Stamped() {
			// A development build: clients built with a plain `go build`
			// carry no build time, so newer cannot be told from older.
			logger.Warn("this console's node-agent-client builds carry no build time; node client builds are recorded but no node will be upgraded automatically (build with `make agent-packages`)")
		}
		// Notifications are queued from now and handled once the
		// workers start below.
		agentUpgradeNotify.Store(agentUpgrades)
	}

	agentDistHandlers := agentdist.NewHandlers(agentdist.Config{
		ConsoleBaseURL:   cfg.ConsoleBaseURL,
		TransportAddr:    cfg.NodeTransportPublicAddr,
		PuppetServerAddr: cfg.PuppetServerPublicAddr,
	})

	// connRegistry stays a nil nodeconnectivity.Registry (not a typed-nil
	// *nodetransport.Registry) when nodeListener itself is nil, so
	// Handlers.listConnected's nil check works correctly rather than
	// panicking on a nil receiver.
	var connRegistry nodeconnectivity.Registry
	if nodeListener != nil {
		connRegistry = nodeListener.Registry()
	} else if surface.HasRoute(routeNodeConnect) {
		// An instance that serves the connectivity routes but holds no
		// node connections (`web`) follows the cluster's instead.
		// Without this it would report every node as not connected.
		// Unclustered there is nothing to follow, and the registry is
		// simply empty.
		registry, stopRegistry, err := nodetransport.StartRegistry(bus)
		if err != nil {
			return fmt.Errorf("failed to start node connection registry: %w", err)
		}
		defer stopRegistry()
		connRegistry = registry
	}

	// infraCerts is derived entirely from cert files/URLs already
	// configured above - no new configuration. Each derivation is
	// best-effort: a failure just means that one certname won't be
	// flagged as infrastructure, logged as a warning rather than
	// failing console startup, matching connRegistry/caClient's own
	// nil-safe posture. See design.md in add-infrastructure-cert-detection.
	infraCerts := &infracert.Set{}
	addSelfCertname := func(label, certFile string) {
		if certFile == "" {
			return
		}
		name, err := infracert.SelfCertname(certFile)
		if err != nil {
			// label is a sentence fragment meant to be interpolated -
			// logged bare it reads as nonsense, so interpolate it here
			// the same way Add does below.
			logger.Warn("failed to determine infrastructure certname",
				"certificate", "the certificate this console uses "+label,
				"file", certFile, "error", err)
			return
		}
		infraCerts.Add(name, "the certificate this console uses "+label)
	}
	addSelfCertname("to connect to openvoxdb", cfg.OpenvoxdbCertFile)

	// Only when the CA-client credential is actually in use. Its file
	// paths are configured unconditionally (so the feature switches on
	// with one variable), but with no URL set nothing reads them - and
	// warning about a file we will never open is pure noise.
	caClientCertFile := cfg.CAClientCertFile
	if cfg.CAClientURL == "" {
		caClientCertFile = ""
	}
	addSelfCertname("as its CA-client credential for certificate status/management", caClientCertFile)
	addSelfCertname("for its node transport's own server identity", cfg.NodeTransportCertFile)

	addPeerCertname := func(label, addr, certFile, keyFile, caFile string) {
		if addr == "" {
			return
		}
		name, err := infracert.PeerCertname(context.Background(), addr, certFile, keyFile, caFile)
		if err != nil {
			logger.Warn("failed to determine infrastructure certname", "server", label, "error", err)
			return
		}
		infraCerts.Add(name, label+"'s own server certificate")
	}
	addPeerCertname("openvoxdb", cfg.OpenvoxdbURL, cfg.OpenvoxdbCertFile, cfg.OpenvoxdbKeyFile, cfg.OpenvoxdbCAFile)
	addPeerCertname("openvoxserver", cfg.CAClientURL, cfg.CAClientCertFile, cfg.CAClientKeyFile, cfg.CAClientCAFile)

	nodeConnectivityHandlers := nodeconnectivity.NewHandlers(connRegistry, caClient, infraCerts, auditWrite(auditlog.CategoryNodes), auditRead(auditlog.CategoryNodes), logger)
	if migrationsOK {
		nodeConnectivityHandlers.SetAgentBuilds(agentUpgrades)
	}

	if migrationsOK {
		bootstrapAdmin(context.Background(), logger, rbacStore, cfg)
	}

	metrics := runtime.NewMetrics()
	metrics.GaugeFunc("console_node_agent_connected", "Nodes currently connected to this instance's node transport.",
		func() float64 {
			if nodeListener == nil {
				return 0
			}
			return float64(nodeListener.Registry().Len())
		})
	metrics.GaugeFunc("console_orchestrator_pending_dispatches", "Dispatch requests this instance has sent and is awaiting a response for.",
		func() float64 { return float64(dispatcher.PendingCount()) })
	metrics.GaugeFunc("console_rbac_revoked_tokens", "Currently-tracked revoked token count.",
		func() float64 { return float64(revoker.Len()) })
	metrics.CounterFunc("console_nats_async_errors_total",
		"Asynchronous NATS client errors - above all slow consumers, each of which means messages were dropped.",
		func() float64 { return float64(bus.AsyncErrors()) })

	// Vulnerability tracking (add-vulnerability-tracking). Provider types
	// are compiled in and registered explicitly here; instances are
	// configured at runtime. Credential fields need
	// CONSOLE_SECRETS_KEY_FILE - without it, providers without credentials
	// (OSV) still work and the rest are refused at configuration time.
	// One Leases per instance, shared by every singleton it runs: each
	// unit of work takes its own named lease, so one instance can hold
	// the vulnerability sync while another holds a code deploy.
	singletonLeases := leases.New(db.Pool, leases.DefaultTTL)

	vulnRegistry := vulnerability.NewRegistry()
	if err := vulnRegistry.Register(osv.Type, tenable.Type); err != nil {
		return fmt.Errorf("failed to register vulnerability provider types: %w", err)
	}
	vulnStore := vulnerability.NewStore(db.Pool, vulnRegistry, secretsSealer)
	vulnEngine := vulnerability.NewEngine(db.Pool)
	vulnEngine.RecordEvents(cfg.AuditFindings >= auditlog.LevelWrites)
	vulnScheduler := vulnerability.NewScheduler(vulnStore, vulnEngine,
		singletonLeases, openvoxdbClient,
		vulnerability.Deps{Pool: db.Pool, HTTPClient: &http.Client{}, Logger: logger}, logger)

	alertStore := alerts.NewStore(db.Pool, alerts.Types(), secretsSealer, groupnodes.NewResolver(classifierStore, openvoxdbClient).NodesInGroups,
		alerts.Deps{HTTPClient: &http.Client{}, ConsoleURL: cfg.ConsoleBaseURL})
	alertWorker := alerts.NewWorker(alertStore, singletonLeases, vulnEngine,
		func(e auditlog.Event) { auditEmitter.Write(auditlog.CategoryFindings, e) }, logger)

	// Route registration is expressed as one builder per named group, so
	// that which groups run is decided by the mode table (see surface.go)
	// rather than by the order of statements here. A group whose mode does
	// not name it is never registered, and a request for it falls through
	// to the mux's own not-found - see the run-modes capability's
	// "Mode-determined service surface".
	groupResolver := groupnodes.NewResolver(classifierStore, openvoxdbClient)

	// Node group scope (add-group-scoped-node-access). A role's
	// permissions apply to the node groups it names; the token carries,
	// per permission, which groups those are; and every route is
	// registered through authorize below, which hands the handler the
	// groups for the permission that gated the request. Handlers that
	// return node data resolve those groups to nodes with nodeScope and
	// show the caller nothing else.
	//
	// One rule, applied here rather than per handler: an endpoint is
	// scoped by the permission that gates it. A handler set that is not
	// given nodeScope shows everything, so each one returning node data
	// has a SetScope call below - and the route sweep test fails for
	// any route that leaks a node outside a narrow scope.
	scopeResolver := nodescope.NewResolver(groupResolver.NodesInGroups)
	nodeScope := nodescope.Func(scopeResolver.FromRequest)
	authorize := func(permission string, next http.HandlerFunc) http.HandlerFunc {
		return verifier.Authorize(permission, func(w http.ResponseWriter, r *http.Request) {
			groups, fleetWide := []int64(nil), false
			if claims, ok := rbac.ClaimsFromContext(r.Context()); ok {
				groups, fleetWide = claims.NodeGroupsFor(permission)
			}
			next(w, r.WithContext(nodescope.WithGrant(r.Context(), groups, fleetWide)))
		})
	}
	packageHandlers := packageinventory.NewHandlers(openvoxdbClient, transport, auditWrite(auditlog.CategoryNodes), auditRead(auditlog.CategoryNodes))
	// The package catalogue's group filter needs the classifier, which
	// packageinventory deliberately doesn't import. It also has to
	// enforce classifier:read itself: the catalogue route is gated on
	// nodes:read, and filtering packages by group would otherwise tell
	// a caller without it which nodes are in that group.
	packageHandlers.SetScope(nodeScope)
	// Pending updates (add-patch-inventory). A scan is a short dispatch,
	// so it goes through the same transport an orchestrator job does.
	patchStore := patchinventory.NewStore(db.Pool)
	patchScanner := patchinventory.NewScanner(dispatcherTransport, patchStore)
	patchScheduler := patchinventory.NewScheduler(patchStore, patchScanner, singletonLeases, openvoxdbClient, logger)
	patchHandlers := patchinventory.NewHandlers(patchStore, patchScanner, openvoxdbClient, auditWrite(auditlog.CategoryNodes))
	patchHandlers.SetScope(nodeScope)
	agentlessHandlers := agentless.NewHandlers(agentlessStore, agentlessExecutor, auditWrite(auditlog.CategoryNodes), actorFromRequest)
	agentlessHandlers.SetScope(nodeScope)
	agentlessHandlers.SetChanged(agentlessDirectory.Invalidate)
	var caStatuses agentless.CertificateStatuses
	if caClient != nil {
		caStatuses = caClient
	}
	agentlessHandlers.SetNodeKnown(agentless.NodeKnown(openvoxdbClient, caStatuses))
	patchCoordinator.SetInventory(patchRunInventory{store: patchStore, scanner: patchScanner, now: time.Now})
	orchestratorHandlers.SetPatches(patchCoordinator)
	// Puppet agent upgrade runs share the patch runs' batch runner and
	// busy check; they upgrade to the target agentpackage keeps.
	puppetAgentUpgrades := orchestrator.NewPuppetAgentUpgradeCoordinator(orchestratorStore, transport, agentPackages, logger)
	puppetAgentUpgrades.SetActivityRecorder(func(action, actor, summary string) {
		orchestratorActivityPublisher.Publish(action, actor, summary)
	})
	puppetAgentUpgrades.SetAuditRecorder(auditWriteNoRequest(auditlog.CategoryNodes))
	orchestratorHandlers.SetPuppetAgentUpgrades(puppetAgentUpgrades)
	// Enroll jobs push the install script, with switch_server, to
	// agentless targets over SSH and replace each with its node once it
	// connects (add-openvox-agent-migration).
	var enrollConnected func(string) bool
	if connRegistry != nil {
		enrollConnected = connRegistry.Lookup
	}
	enrollCoordinator := orchestrator.NewEnrollCoordinator(orchestratorStore, agentless.NewEnroller(agentless.EnrollerConfig{
		Store: agentlessStore, Executor: agentlessExecutor, Script: agentDistHandlers.SwitchServerScript,
		Connected: enrollConnected,
		Audit:     auditWriteNoRequest(auditlog.CategoryNodes),
		Activity: func(action, actor, summary string) {
			orchestratorActivityPublisher.Publish(action, actor, summary)
		},
		Changed: agentlessDirectory.Invalidate,
	}), logger)
	enrollCoordinator.SetActivityRecorder(func(action, actor, summary string) {
		orchestratorActivityPublisher.Publish(action, actor, summary)
	})
	enrollCoordinator.SetAuditRecorder(auditWriteNoRequest(auditlog.CategoryNodes))
	orchestratorHandlers.SetEnrollments(enrollCoordinator, scopeFor(nodeScope, agentlessManagePermission), cfg.PuppetServerPublicAddr)
	// Maintenance windows and blackouts (add-maintenance-windows). Every
	// job started through the Starter is held to them, whatever starts it.
	windowService := windows.NewService(windows.NewStore(db.Pool), classifierStore, func(ctx context.Context) (map[string]map[string]any, error) {
		fleet, err := openvoxdbClient.FleetFacts(ctx)
		if err != nil {
			return nil, err
		}
		facts := make(map[string]map[string]any, len(fleet))
		for _, node := range fleet {
			facts[node.Certname] = node.Facts
		}
		return facts, nil
	})
	windowService.SetRecorders(func(action, actor, summary string) {
		orchestratorActivityPublisher.Publish(action, actor, summary)
	}, auditWriteNoRequest(auditlog.CategoryOrchestrator))
	windowHandlers := windows.NewHandlers(windowService, actorFromRequest, managedGroups(windows.ManagePermission), auditRead(auditlog.CategoryOrchestrator))
	windowHandlers.SetScope(nodeScope)
	orchestratorHandlers.SetWindows(windowService, scopeFor(nodeScope, windows.OverridePermission))
	orchestratorHandlers.SetScope(nodeScope)
	// Which tasks a caller may run is a second limit on the same
	// permission: orchestrator:run on a set of nodes, for a set of tasks.
	// Every handler set that starts, saves or lists tasks is given it,
	// and TestTaskPermissions_EveryTaskHandlerIsLimitedOnEveryInstance fails for one that is not.
	taskScope := taskScopeFunc(scopeResolver)
	orchestratorHandlers.SetTaskScope(taskScope)

	// Plans from environment code (add-code-plans). They are read from the
	// code directory this instance deploys to, and run by this instance.
	codePlanLoader := codeplans.NewLoader(cfg.CodeDirPath)
	codePlanCoordinator := codeplans.NewCoordinator(codePlanLoader, orchestratorHandlers.Starter(), orchestratorStore, logger)
	codePlanCoordinator.SetActivityRecorder(func(action, actor, summary string) {
		orchestratorActivityPublisher.Publish(action, actor, summary)
	})
	codePlanCoordinator.SetAuditRecorder(auditWriteNoRequest(auditlog.CategoryOrchestrator))
	codePlanHandlers := codeplans.NewHandlers(codePlanLoader, codePlanCoordinator, actorFromRequest)
	codePlanHandlers.SetScope(nodeScope)
	codePlanHandlers.SetTaskScope(taskScope)
	codePlanHandlers.SetOverride(orchestratorHandlers.Override)
	orchestratorHandlers.SetAuditWrite(auditWrite(auditlog.CategoryOrchestrator))
	// A job's targets can be a PQL query or a node group as well as a
	// list of nodes; the orchestrator resolves either through these,
	// and narrows the answer to the caller's node scope itself.
	groupLookup := func(ctx context.Context, id int64) (string, []string, error) {
		group, err := classifierStore.GetGroup(ctx, id)
		if errors.Is(err, classifier.ErrNotFound) {
			return "", nil, orchestrator.ErrGroupNotFound
		}
		if err != nil {
			return "", nil, err
		}
		certnames, err := groupResolver.GroupCertnames(ctx, id)
		if errors.Is(err, classifier.ErrNotFound) {
			return "", nil, orchestrator.ErrGroupNotFound
		}
		return group.Name, certnames, err
	}
	orchestratorHandlers.SetTargetSources(openvoxdbClient.Query, groupLookup)
	// Change previews (add-change-previews) compile on the Puppet server
	// and contact no node. The instance asked runs them, so they stop with
	// it: ctx is the console's own.
	previewConfig := preview.Config{
		Store:       preview.NewStore(db.Pool),
		Targets:     orchestrator.NewTargetResolver(openvoxdbClient.Query, groupLookup),
		Facts:       previewFacts(openvoxdbClient),
		GroupSets:   groupResolver.GroupSets,
		Concurrency: cfg.PreviewConcurrency,
		Activity: func(action, actor, summary string) {
			codemanagerActivityPublisher.Publish(action, actor, summary)
		},
		Audit:  auditWriteNoRequest(auditlog.CategoryCode),
		Logger: logger,
	}
	if taskCatalog != nil {
		previewConfig.Server = taskCatalog
	}
	previewCtx, stopPreviews := context.WithCancel(ctx)
	previews := preview.NewService(previewCtx, previewConfig)
	// Before the database closes, so that a preview cut short says so.
	defer func() {
		stopPreviews()
		previews.Wait()
	}()
	previewHandlers := preview.NewHandlers(previews, actorFromRequest, auditRead(auditlog.CategoryCode))
	previewHandlers.SetScope(nodeScope, readableNodes(nodeScope))
	agentUpgradeHandlers.SetScope(nodeScope)
	puppetAgentHandlers.SetScope(nodeScope)
	nodeConnectivityHandlers.SetScope(nodeScope)
	codemanagerHandlers.SetScope(nodeScope)
	// Scheduled jobs (add-pql-targeting-and-scheduled-jobs). A schedule
	// is started through the same Starter as an on-demand request, with
	// its owner's permissions and node scope as they are when it fires.
	schedules := scheduler.NewService(scheduler.NewStore(db.Pool), orchestratorHandlers.Starter(),
		scheduleAuthority(rbacStore, scopeResolver), secretsSealer, logger)
	schedules.SetRecorders(func(action, actor, summary string) {
		orchestratorActivityPublisher.Publish(action, actor, summary)
	}, auditWriteNoRequest(auditlog.CategoryOrchestrator))
	scheduleHandlers := scheduler.NewHandlers(schedules, func(r *http.Request) scheduler.Owner {
		owner := scheduler.Owner{Name: actorFromRequest(r), Kind: scheduler.OwnerUser}
		if claims, ok := rbac.ClaimsFromContext(r.Context()); ok && claims.Type == rbac.TokenTypeService {
			owner.Kind = scheduler.OwnerServiceToken
		}
		return owner
	}, auditRead(auditlog.CategoryOrchestrator))
	scheduleHandlers.SetScope(nodeScope)
	scheduleHandlers.SetTaskScope(taskScope)

	// Saved plans (add-plans-ui-and-account-policy): templates checked
	// through the same Starter that runs them. They name no nodes, so
	// they are not limited by node scope; running one is.
	savedPlans := plans.NewService(plans.NewStore(db.Pool), orchestratorHandlers.Starter())
	savedPlans.SetRecorders(func(action, actor, summary string) {
		orchestratorActivityPublisher.Publish(action, actor, summary)
	}, auditWriteNoRequest(auditlog.CategoryOrchestrator))
	savedPlanHandlers := plans.NewHandlers(savedPlans, actorFromRequest, auditRead(auditlog.CategoryOrchestrator))
	savedPlanHandlers.SetTaskScope(taskScope)
	taskCatalogHandlers := taskcatalog.NewHandlers(taskCatalog)
	taskCatalogHandlers.SetTaskScope(taskScope)

	// Agent access (add-agent-api). What an agent asks to change is stored
	// as a request and started, through the same Starter, only when a
	// person approves it. The endpoint itself is registered only when
	// CONSOLE_MCP_ENABLED is set, but approving what is already stored
	// does not depend on it.
	agentRequests := agentrequests.NewService(agentrequests.NewStore(db.Pool), orchestratorHandlers.Starter(), codePlanCoordinator,
		agentAuthority(rbacStore, scopeResolver, time.Now), secretsSealer)
	agentRequests.SetLimits(cfg.AgentRequestTTL, 0)
	agentRequests.SetRecorders(func(action, actor, summary string) {
		orchestratorActivityPublisher.Publish(action, actor, summary)
	}, auditWriteNoRequest(auditlog.CategoryOrchestrator))
	agentRequestHandlers := agentrequests.NewHandlers(agentRequests, nodeScope,
		approverFor(scopeResolver, actorFromRequest), auditRead(auditlog.CategoryOrchestrator))
	var mcpHandler *agentapi.Handler
	if cfg.MCPEnabled {
		mcpHandler = agentapi.New(agentapi.Config{
			Verifier: verifier, Requests: agentRequests, RatePerMinute: cfg.MCPRatePerMinute, Version: runtime.Version, Logger: logger,
			Caller: agentCaller(rbacStore, nodeScope, taskScope),
		})
	}

	complianceStore := compliance.NewStore(db.Pool)
	complianceRecorder := compliance.NewRecorder(complianceStore, openvoxdbClient, singletonLeases, logger)
	complianceHandlers := compliance.NewHandlers(compliance.Config{
		Store: complianceStore, Source: openvoxdbClient, Scope: nodeScope,
		Unmanaged: groupResolver.WithoutClasses,
		ResolveGroup: func(r *http.Request, groupID int64) ([]string, error) {
			claims, ok := rbac.ClaimsFromContext(r.Context())
			if !ok || !claims.HasPermission("classifier:read") {
				return nil, compliance.ErrGroupForbidden
			}
			certnames, err := groupResolver.GroupCertnames(r.Context(), groupID)
			if errors.Is(err, classifier.ErrNotFound) {
				return nil, compliance.ErrGroupNotFound
			}
			return certnames, err
		},
		AuditRead: auditRead(auditlog.CategoryNodes), AuditWrite: auditWrite(auditlog.CategoryNodes),
	})
	// Benchmark scans (add-benchmark-scans): jobs on the batch runner, whose
	// results the benchmark package keeps.
	benchmarkStore := benchmark.NewStore(db.Pool)
	benchmarkScans := orchestrator.NewBenchmarkCoordinator(orchestratorStore, transport, benchmarkStore, logger)
	benchmarkScans.SetActivityRecorder(func(action, actor, summary string) {
		orchestratorActivityPublisher.Publish(action, actor, summary)
	})
	benchmarkScans.SetAuditRecorder(auditWriteNoRequest(auditlog.CategoryNodes))
	orchestratorHandlers.SetBenchmarks(benchmarkScans)
	var benchmarkConnected func(string) bool
	if connRegistry != nil {
		benchmarkConnected = connRegistry.Lookup
	}
	benchmarkScheduler := benchmark.NewScheduler(benchmark.SchedulerConfig{
		Store: benchmarkStore, Leases: singletonLeases, Nodes: openvoxdbClient, Members: groupResolver.Members,
		Connected: benchmarkConnected, Ask: benchmarkScans.Refresh, Start: orchestratorHandlers.Starter().StartBenchmark, Logger: logger,
	})
	benchmarkHandlers := benchmark.NewHandlers(benchmark.HandlersConfig{
		Service: benchmark.NewService(benchmarkStore, openvoxdbClient, groupResolver.Members, func(action, actor, summary string) {
			orchestratorActivityPublisher.Publish(action, actor, summary)
		}, auditWriteNoRequest(auditlog.CategoryNodes)),
		Actor: actorFromRequest, Scope: nodeScope, Managed: managedGroups(benchmark.ManagePermission), Groups: classifierStore,
		ResolveGroup: func(r *http.Request, groupID int64) ([]string, error) {
			claims, ok := rbac.ClaimsFromContext(r.Context())
			if !ok || !claims.HasPermission("classifier:read") {
				return nil, benchmark.ErrGroupForbidden
			}
			certnames, err := groupResolver.GroupCertnames(r.Context(), groupID)
			if errors.Is(err, classifier.ErrNotFound) {
				return nil, benchmark.ErrGroupNotFound
			}
			return certnames, err
		},
		AuditRead: auditRead(auditlog.CategoryNodes),
	})
	patchHandlers.SetGroupResolver(func(r *http.Request, groupID int64) ([]string, error) {
		claims, ok := rbac.ClaimsFromContext(r.Context())
		if !ok || !claims.HasPermission("classifier:read") {
			return nil, patchinventory.ErrGroupForbidden
		}
		return groupResolver.GroupCertnames(r.Context(), groupID)
	})
	packageHandlers.SetGroupResolver(func(r *http.Request, groupID int64) ([]string, error) {
		claims, ok := rbac.ClaimsFromContext(r.Context())
		if !ok || !claims.HasPermission("classifier:read") {
			return nil, packageinventory.ErrGroupForbidden
		}
		return groupResolver.GroupCertnames(r.Context(), groupID)
	})
	// The repository overview's node counts need openvoxdb and the
	// classifier, neither of which codemanager imports. Both readings
	// are assembled here and handed in, the same shape as
	// packageHandlers.SetGroupResolver above.
	// Serializes deploys of the same environment across instances: web
	// mode carries the code manager, so two web instances can receive
	// deploy webhooks concurrently and would otherwise run g10k against
	// the same directory at the same time.
	codemanagerHandlers.SetDeployLeases(singletonLeases)
	// After each deploy, tell the Puppet servers to drop their cached copy
	// of the environment: with environment_timeout = unlimited they would
	// otherwise keep compiling the code they loaded before the deploy. The
	// servers are the configured one plus each server openvoxdb says
	// compiled a catalog recently, all reached with the task catalogue's
	// credential.
	if cfg.PuppetServerURL != "" {
		codemanagerHandlers.SetEnvironmentCacheFlush(&codemanager.EnvironmentCacheFlush{
			Primary:   cfg.PuppetServerURL,
			Addresses: cfg.PuppetServerAddresses,
			Servers: func(ctx context.Context) ([]string, error) {
				return openvoxdbClient.ReportProducers(ctx, time.Now().Add(-compileServerWindow))
			},
			Flush: func(ctx context.Context, baseURL, environment string) error {
				if taskCatalog == nil {
					// A server is configured, but its credential could
					// not be loaded: no deploy can go live, which must
					// not read as "no server configured".
					return fmt.Errorf("the console's credential for it could not be loaded: %w", taskCatalogErr)
				}
				err := taskCatalog.WithURL(baseURL).FlushEnvironmentCache(ctx, environment)
				var forbidden *taskcatalog.ForbiddenError
				if errors.As(err, &forbidden) {
					return codemanager.Refused(err)
				}
				return err
			},
		})
	}
	codemanagerHandlers.SetUsageResolver(codemanager.NewUsageResolver(
		// Assigned: what classification would send each node. The
		// resolver merges every matching group by priority, so a node
		// matching several groups yields the one environment it would
		// actually be sent to rather than one entry per group.
		func(ctx context.Context) ([]codemanager.NodeEnvironment, error) {
			assigned, err := groupResolver.AssignedEnvironments(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]codemanager.NodeEnvironment, 0, len(assigned))
			for _, node := range assigned {
				out = append(out, codemanager.NodeEnvironment{
					Certname:    node.Certname,
					Environment: node.Environment,
				})
			}
			return out, nil
		},
		// Reporting: what each node last actually ran. The nodes entity
		// already carries report_environment, so this is one query.
		func(ctx context.Context) ([]codemanager.NodeEnvironment, error) {
			nodes, err := openvoxdbClient.Nodes(ctx)
			if err != nil {
				return nil, err
			}
			reporting := make([]codemanager.NodeEnvironment, 0, len(nodes))
			for _, node := range nodes {
				reporting = append(reporting, codemanager.NodeEnvironment{
					Certname:    node.Certname,
					Environment: node.ReportEnvironment,
				})
			}
			return reporting, nil
		},
	))

	// The status reporter describes this instance to the rest of the
	// cluster. Built in every mode: an instance that cannot describe
	// itself is absent from the stack status page while still running,
	// which is the most misleading answer available.
	statusReporter := stackstatus.NewReporter(stackstatus.Config{
		Mode:    cfg.Mode.String(),
		Address: cfg.HTTPAddr,
		Version: runtime.Version,
		Workers: surface.Workers,
		Dependencies: []stackstatus.Checker{
			db, bus,
			stackstatus.OpenvoxdbChecker{Client: openvoxdbClient},
			stackstatus.CAClientChecker{Client: caClient},
		},
		// An absent target is what marks a dependency not-configured, so
		// an optional dependency that was never configured reads as a
		// deployment choice rather than a fault.
		// Redacted: a target is shown so an operator can tell a
		// misconfiguration from an outage, which needs the host and
		// database name - not the password the Postgres DSN carries.
		Targets: map[string]string{
			stackstatus.DepPostgres:  stackstatus.RedactTarget(cfg.PostgresDSN),
			stackstatus.DepNATS:      "embedded",
			stackstatus.DepOpenvoxdb: stackstatus.RedactTarget(cfg.OpenvoxdbURL),
			stackstatus.DepCAClient:  stackstatus.RedactTarget(cfg.CAClientURL),
		},
		Extra: func() []stackstatus.Dependency {
			// Only where the check runs: see RunAccessChecks below.
			if !surface.HasRoute(routeCodeManager) {
				return nil
			}
			return puppetServerDependencies(cfg.PuppetServerURL, codemanagerHandlers.Access())
		},
		View: func() stackstatus.ClusterView {
			local := bus.LocalView()
			return stackstatus.ClusterView{
				Attachment:      attachmentFor(cfg),
				RoutedPeers:     local.RoutedPeers,
				LeafConnections: local.LeafConnections,
			}
		},
	})

	routeBuilders := map[string]func(mux *http.ServeMux){
		routeOperational: func(mux *http.ServeMux) {
			mux.Handle("/health", runtime.HealthHandler(cfg.Mode, db, bus))
			mux.Handle("/metrics", metrics.Handler())
			// Unauthenticated, like /health - the version string isn't sensitive,
			// and the footer that displays it (see layout.html.tmpl) renders
			// before login on every page.
			mux.HandleFunc("/api/v1/version", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]string{"version": runtime.Version})
			})
		},
		routeRBAC: func(mux *http.ServeMux) {
			rbacHandlers.Register(mux)
		},
		routeInventory: func(mux *http.ServeMux) {
			inventoryHandlers := inventory.NewHandlers(openvoxdbClient, caClient, auditWrite(auditlog.CategoryNodes), auditRead(auditlog.CategoryNodes))
			inventoryHandlers.SetScope(nodeScope)
			inventoryHandlers.Register(mux, authorize)
			agentlessHandlers.Register(mux, authorize)
		},
		routeNodeConnect: func(mux *http.ServeMux) {
			nodeConnectivityHandlers.Register(mux, authorize)
			agentUpgradeHandlers.Register(mux, authorize)
			puppetAgentHandlers.Register(mux, authorize)
		},
		routePackages: func(mux *http.ServeMux) {
			packageHandlers.Register(mux, authorize)
			patchHandlers.Register(mux, authorize)
		},
		routeReporting: func(mux *http.ServeMux) {
			reportingHandlers := reporting.NewHandlers(openvoxdbClient, auditRead(auditlog.CategoryNodes))
			reportingHandlers.SetScope(nodeScope)
			reportingHandlers.Register(mux, authorize)
		},
		routeCompliance: func(mux *http.ServeMux) {
			complianceHandlers.Register(mux, authorize)
			benchmarkHandlers.Register(mux, authorize)
		},
		routeClassifier: func(mux *http.ServeMux) {
			classifierHandlers := classifier.NewHandlers(
				classifierStore, recordActivity(classifierActivityPublisher),
				auditWrite(auditlog.CategoryClassifier), auditRead(auditlog.CategoryClassifier),
			)
			classifierHandlers.SetClassChecker(checkGroupClasses(classCatalog))
			classifierHandlers.Register(mux, authorize)
			classcatalog.NewHandlers(classCatalog).Register(mux, authorize)
			peimport.NewHandlers(classifierStore, openvoxdbClient, checkGroupClasses(classCatalog), nodeScope,
				recordActivity(classifierActivityPublisher), auditWrite(auditlog.CategoryClassifier)).Register(mux, authorize)
		},
		routeENC: func(mux *http.ServeMux) {
			encapi.NewHandlers(classifierStore, openvoxdbClient).Register(mux, authorize)
		},
		routeGroupNodes: func(mux *http.ServeMux) {
			groupNodesHandlers := groupnodes.NewHandlers(classifierStore, openvoxdbClient, auditRead(auditlog.CategoryClassifier))
			groupNodesHandlers.SetScope(nodeScope)
			groupNodesHandlers.Register(mux, authorize)
		},
		routeVulnerability: func(mux *http.ServeMux) {
			vulnHandlers := vulnerability.NewHandlers(vulnStore, vulnEngine, vulnScheduler, openvoxdbClient,
				auditWrite(auditlog.CategoryVulnerabilities), auditRead(auditlog.CategoryVulnerabilities))
			vulnHandlers.SetScope(nodeScope)
			vulnHandlers.Register(mux, authorize)
			alerts.NewHandlers(alertStore, nodeScope, auditWrite(auditlog.CategoryVulnerabilities)).Register(mux, authorize)
		},
		routeActivity: func(mux *http.ServeMux) {
			activity.NewHandlers(activityStore).Register(mux, authorize)
		},
		routeCodeManager: func(mux *http.ServeMux) {
			codemanagerHandlers.Register(mux, authorize)
			previewHandlers.Register(mux, authorize)
		},
		routeOrchestrator: func(mux *http.ServeMux) {
			orchestratorHandlers.Register(mux, authorize)
			agentRequestHandlers.Register(mux, authorize)
			agentapi.RegisterOpenAPI(mux, verifier, runtime.Version)
			if mcpHandler != nil {
				mcpHandler.Register(mux)
			}
			codePlanHandlers.Register(mux, authorize)
			scheduleHandlers.Register(mux, authorize)
			savedPlanHandlers.Register(mux, authorize)
			windowHandlers.Register(mux, authorize)
			taskCatalogHandlers.Register(mux, authorize)
		},
		routeAgentDist: func(mux *http.ServeMux) {
			agentDistHandlers.Register(mux)
		},
		routeStatus: func(mux *http.ServeMux) {
			stackstatus.NewHandlers(bus, statusReporter).Register(mux, authorize)
		},
		routeWebUI: func(mux *http.ServeMux) {
			mux.Handle("/", webHandler)
		},
	}

	mux := http.NewServeMux()
	// Registered in allRoutes order, not map order: "/" is a catch-all and
	// must come last. Ranging over routeBuilders directly would be
	// nondeterministic.
	for _, name := range allRoutes {
		if !surface.HasRoute(name) {
			continue
		}
		build, ok := routeBuilders[name]
		if !ok {
			return fmt.Errorf("run mode %q names route group %q, which has no builder", cfg.Mode, name)
		}
		build(mux)
	}
	logger.Info("routes registered", "mode", cfg.Mode, "groups", surface.Routes)
	if mcpHandler != nil {
		// Read tools call the console's own API in process, through this
		// router, with the agent's token.
		mcpHandler.SetInternal(mux)
		logger.Info("agent endpoint enabled", "path", "/mcp", "ratePerMinute", cfg.MCPRatePerMinute)
	}

	srv := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: runtime.WrapMux(mux, metrics),
	}

	// Signal handling belongs to the entrypoint, not here: ctx arrives
	// already wired to it, so a test can drive shutdown by canceling
	// its own context instead of raising a signal at the test binary.

	if surface.HasWorker(workerDependencyHealth) {
		go runtime.PollDependencyHealth(ctx, metrics, db, bus)
	}
	// Runs with the code manager's routes rather than as a worker of its
	// own: its result is what this instance's Code and Status pages show,
	// so every instance serving them needs its own.
	if surface.HasRoute(routeCodeManager) {
		go codemanagerHandlers.RunAccessChecks(ctx)
	}
	if surface.HasWorker(workerDispatcher) {
		go dispatcher.Run(ctx)
		go patchCoordinator.Run(ctx)
		go puppetAgentUpgrades.Run(ctx)
		go benchmarkScans.Run(ctx)
		go enrollCoordinator.Run(ctx)
		go codePlanCoordinator.Run(ctx)
	}

	// Workers start only now: see the construction comment above.
	if initialRunTriggerImpl != nil && surface.HasWorker(workerInitialRun) {
		initialRunTriggerImpl.Start(ctx)
		defer initialRunTriggerImpl.Stop()
	}
	if runAgentUpgrades {
		agentUpgrades.Start(ctx)
		defer agentUpgrades.Stop()
	}
	// The scheduler's tables come from migrations; with them unapplied it
	// would only log failures every tick. Syncs stop when ctx is canceled
	// (their leases simply expire if the process exits first).
	if migrationsOK && surface.HasWorker(workerVulnScheduler) {
		go vulnScheduler.Run(ctx)
	}
	if migrationsOK && surface.HasWorker(workerVulnAlerts) {
		go alertWorker.Run(ctx)
	}
	if migrationsOK && surface.HasWorker(workerPatchScanner) {
		go patchScheduler.Run(ctx)
	}
	if migrationsOK && surface.HasWorker(workerBenchmarkScanner) {
		go benchmarkScheduler.Run(ctx)
	}
	if migrationsOK && surface.HasWorker(workerComplianceRecorder) {
		go complianceRecorder.Run(ctx)
	}
	// Fails jobs left running by an instance that stopped before its
	// dispatches finished. Leased, so exactly one instance reaps even
	// though several may run this worker.
	if migrationsOK && surface.HasWorker(workerJobReaper) {
		reaper := orchestrator.NewReaper(db.Pool, logger)
		go func() {
			ticker := time.NewTicker(jobReaperInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if _, err := singletonLeases.Hold(ctx, jobReaperLease, func(ctx context.Context) error {
						if _, err := reaper.ReapOnce(ctx); err != nil {
							return err
						}
						if err := previews.Tidy(ctx); err != nil {
							return err
						}
						// Requests an agent made that nobody decided in time.
						_, err := agentRequests.Expire(ctx)
						return err
					}); err != nil {
						logger.Warn("failed to reap stale jobs", "error", err)
					}
				}
			}
		}()
	}

	// Fires scheduled jobs. Not leased: every instance running it looks
	// for due schedules, and each due time is claimed by exactly one of
	// them (see internal/scheduler). Its tables come from migrations.
	if migrationsOK && surface.HasWorker(workerScheduler) {
		go schedules.Run(ctx)
	}

	if surface.HasWorker(workerStatusResponder) {
		sub, err := stackstatus.Respond(bus, statusReporter)
		if err != nil {
			return fmt.Errorf("failed to start status responder: %w", err)
		}
		defer sub.Unsubscribe()
	}

	logger.Info("workers started", "mode", cfg.Mode, "workers", surface.Workers)

	go func() {
		<-ctx.Done()
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("error during HTTP server shutdown", "error", err)
		}
	}()

	logger.Info("console ready", "addr", cfg.HTTPAddr, "mode", cfg.Mode)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("HTTP server error: %w", err)
	}

	// ErrServerClosed is the ordinary shutdown path: the goroutine above
	// called Shutdown because ctx was canceled.
	return nil
}

// revocationAnnouncingClient is the CA client with one addition: once
// the CA has accepted a revocation or clean, every instance is told, so
// the node's connections are dropped wherever they are terminated.
// Announcing is best-effort - the CA's decision stands either way, and
// each instance's CRL refresh enforces it within a minute regardless.
type revocationAnnouncingClient struct {
	nodeconnectivity.CertStatusClient
	bus    *messaging.Bus
	logger *slog.Logger
}

func (c revocationAnnouncingClient) Revoke(ctx context.Context, certname string) error {
	if err := c.CertStatusClient.Revoke(ctx, certname); err != nil {
		return err
	}
	c.announce(certname)
	return nil
}

func (c revocationAnnouncingClient) Clean(ctx context.Context, certname string) error {
	if err := c.CertStatusClient.Clean(ctx, certname); err != nil {
		return err
	}
	c.announce(certname)
	return nil
}

func (c revocationAnnouncingClient) announce(certname string) {
	if err := nodetransport.AnnounceCertificateRevoked(c.bus, certname); err != nil {
		c.logger.Warn("failed to announce certificate revocation; nodes will be disconnected at the next CRL refresh",
			"certname", certname, "error", err)
	}
}

// bootstrapAdmin creates the very first admin user (with every permission)
// when the users table is empty and CONSOLE_BOOTSTRAP_ADMIN_USERNAME/
// _PASSWORD are set. It's a no-op, not a fatal error, in every other case
// - a database that already has users, or one where the operator hasn't
// (yet) provided bootstrap credentials.
func bootstrapAdmin(ctx context.Context, logger *slog.Logger, store *rbac.Store, cfg runtime.Config) {
	empty, err := store.UsersEmpty(ctx)
	if err != nil {
		logger.Warn("could not check for existing users; skipping admin bootstrap", "error", err)
		return
	}
	if !empty {
		return
	}
	if cfg.BootstrapAdminUsername == "" || cfg.BootstrapAdminPassword == "" {
		logger.Warn("no users exist yet and CONSOLE_BOOTSTRAP_ADMIN_USERNAME/PASSWORD are not set; nobody can log in until a user is created")
		return
	}

	// The first administrator's password meets the account policy like
	// any other. Nothing is created otherwise: an administrator with a
	// password that would be refused anywhere else is not a start worth
	// making, and the message says exactly what to change.
	policy, err := store.AccountPolicy(ctx)
	if err != nil {
		policy = rbac.DefaultAccountPolicy()
	}
	if failed := rbac.CheckPassword(policy, cfg.BootstrapAdminUsername, cfg.BootstrapAdminPassword); len(failed) > 0 {
		logger.Error("CONSOLE_BOOTSTRAP_ADMIN_PASSWORD does not meet the account policy, so no administrator was created; set a password that does and start again",
			"problem", (&rbac.PasswordRuleError{Rules: failed, Policy: policy}).Error(), "rules", failed)
		return
	}

	role, err := store.CreateRole(ctx, "admin", allPermissions)
	if err != nil {
		logger.Error("failed to bootstrap admin role", "error", err)
		return
	}
	user, err := store.CreateUser(ctx, cfg.BootstrapAdminUsername, cfg.BootstrapAdminPassword)
	if err != nil {
		logger.Error("failed to bootstrap admin user", "error", err)
		return
	}
	if err := store.AssignRole(ctx, user.ID, role.ID); err != nil {
		logger.Error("failed to assign admin role to bootstrap user", "error", err)
		return
	}
	logger.Info("bootstrapped first admin user", "username", cfg.BootstrapAdminUsername)
}

// openAuditOutput returns where audit events should be written: stdout
// when path is empty, or the opened file at path. Never fatal - matches
// this project's "never fatal at startup" posture (same as the node
// transport, OIDC discovery, see runtime.Config) - a bad path degrades
// to the default rather than refusing to start.
func openAuditOutput(logger *slog.Logger, path string) io.Writer {
	if path == "" {
		return os.Stdout
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		logger.Warn("could not open configured audit log path; falling back to stdout", "path", path, "error", err)
		return os.Stdout
	}
	return f
}

// loadCodeSources resolves the two mutually exclusive ways of declaring
// what the code manager deploys from into the single list the Deployer
// takes: a sources file naming any number of control repos, or
// CONSOLE_CONTROL_REPO_URL naming one.
//
// The single-repo form becomes a source named "control" with no prefix.
// Both halves of that matter for an upgrade: the name is what existing
// deploy history rows already carry, and the absent prefix is what
// keeps its branches deploying to environments/<branch> rather than
// moving every environment openvoxserver is compiling from.
//
// Neither configured is not an error - code deployment is simply
// inactive, and the deploy endpoints say so per request (see
// runtime.Config's "never fatal at startup" posture).
func loadCodeSources(cfg runtime.Config) (codemanager.Sources, error) {
	if cfg.CodeSourcesPath != "" {
		return codemanager.LoadSourcesFile(cfg.CodeSourcesPath)
	}
	if cfg.ControlRepoURL != "" {
		return codemanager.Sources{{
			Name:   codemanager.DefaultSourceName,
			Remote: cfg.ControlRepoURL,
		}}, nil
	}
	return nil, nil
}

// compileServerWindow is how far back the post-deploy flush looks in
// openvoxdb for servers that compiled catalogs. Several days, so a
// server that serves a weekly-run group or sat idle over a weekend is
// still flushed; a server retired within it fails its flush (recorded
// as activity) until it ages out.
const compileServerWindow = 7 * 24 * time.Hour
