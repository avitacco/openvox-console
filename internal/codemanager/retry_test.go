package codemanager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
)

// recordingBus keeps what is published.
type recordingBus struct{ events []DeployedEvent }

func (b *recordingBus) Publish(_ string, data []byte) error {
	var e DeployedEvent
	if err := json.Unmarshal(data, &e); err != nil {
		return err
	}
	b.events = append(b.events, e)
	return nil
}

type retryEnv struct {
	t        *testing.T
	h        *Handlers
	store    *Store
	bus      *recordingBus
	flush    *recordingFlush
	activity []recordedActivity
	audit    []auditlog.Event
	// environment is unique to the test: the table is shared.
	environment string
}

const retryServer = "https://openvoxserver:8140"

// newRetryEnv builds Handlers whose deployer cannot run: a retry that
// tried to fetch code would fail.
func newRetryEnv(t *testing.T) *retryEnv {
	t.Helper()
	e := &retryEnv{
		t: t, store: testStore(t), bus: &recordingBus{}, flush: &recordingFlush{fail: map[string]error{}},
		environment: fmt.Sprintf("retry_%d", time.Now().UnixNano()),
	}
	deployer := NewDeployer(Config{G10KBinPath: "/nonexistent/g10k", Sources: singleSource("file:///nonexistent"), CodeDirPath: t.TempDir()})
	e.h = NewHandlers(deployer, e.store, e.bus, "", slog.New(slog.NewTextHandler(io.Discard, nil)),
		func(_ *http.Request, action, summary string) {
			e.activity = append(e.activity, recordedActivity{action, summary})
		},
		noopActor, func(_ *http.Request, ev auditlog.Event) { e.audit = append(e.audit, ev) }, noopRecordAudit)
	e.h.SetEnvironmentCacheFlush(&EnvironmentCacheFlush{Primary: retryServer, Flush: e.flush.flush})
	e.h.SetDeployLeases(alwaysFree{})
	return e
}

// deploy records a finished deploy with the given answer of the server.
func (e *retryEnv) deploy(status string, detail *ActivationDetail) int64 {
	e.t.Helper()
	ctx := context.Background()
	id, err := e.store.CreateDeploy(ctx, DefaultSourceName, "abc123", "someone")
	if err != nil {
		e.t.Fatal(err)
	}
	if err := e.store.CompleteDeploy(ctx, id, status, "", &e.environment, nil); err != nil {
		e.t.Fatal(err)
	}
	if detail != nil {
		if err := e.store.SetActivation(ctx, id, *detail); err != nil {
			e.t.Fatal(err)
		}
	}
	return id
}

func notLive() *ActivationDetail {
	return &ActivationDetail{Servers: []ServerResult{{Server: retryServer, URL: retryServer, Result: ServerRefused, Reason: "old reason"}}}
}

func (e *retryEnv) retry(id any) *httptest.ResponseRecorder {
	e.t.Helper()
	mux := http.NewServeMux()
	e.h.Register(mux, func(_ string, next http.HandlerFunc) http.HandlerFunc { return next })
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/code-deploys/%v/activate", id), nil))
	return rec
}

func (e *retryEnv) get(id int64) Deploy {
	e.t.Helper()
	d, err := e.store.GetDeploy(context.Background(), id)
	if err != nil {
		e.t.Fatal(err)
	}
	return d
}

func activationOf(d Deploy) string {
	if d.Activation == nil {
		return ""
	}
	return *d.Activation
}

func TestActivateDeploy_Success(t *testing.T) {
	e := newRetryEnv(t)
	id := e.deploy(StatusSucceeded, notLive())

	rec := e.retry(id)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var got Deploy
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if activationOf(got) != ActivationLive || got.Status != StatusSucceeded || got.ActivationDetail.Servers[0].Reason != "" {
		t.Errorf("deploy = %+v, want live, still succeeded, with no old reason", got)
	}
	if activationOf(e.get(id)) != ActivationLive {
		t.Error("the new state was not recorded")
	}
	if !slices.Equal(e.flush.envs, []string{e.environment}) {
		t.Errorf("told the server about %v", e.flush.envs)
	}
	if len(e.bus.events) != 1 || e.bus.events[0].Environment != e.environment || e.bus.events[0].Ref != "abc123" {
		t.Errorf("events = %+v, want the deploy announced again", e.bus.events)
	}
	if len(e.activity) != 1 || e.activity[0].action != "deploy.activated" {
		t.Errorf("activity = %+v", e.activity)
	}
	if len(e.audit) != 1 || e.audit[0].Action != "deploy.activated" || e.audit[0].ResourceID != fmt.Sprint(id) {
		t.Errorf("audit = %+v", e.audit)
	}
}

func TestActivateDeploy_StillRefused(t *testing.T) {
	e := newRetryEnv(t)
	id := e.deploy(StatusSucceeded, notLive())
	e.flush.fail[retryServer] = Refused(errors.New("new reason"))

	rec := e.retry(id)

	got := e.get(id)
	if rec.Code != http.StatusOK || activationOf(got) != ActivationNotLive || got.ActivationDetail.Servers[0].Reason != "new reason" {
		t.Errorf("status = %d, deploy = %+v; want 200, not live, for the current reason", rec.Code, got)
	}
	if len(e.bus.events) != 0 {
		t.Errorf("announced code that is not live: %+v", e.bus.events)
	}
	if len(e.activity) != 1 || e.activity[0].action != "deploy.activation_failed" || !strings.Contains(e.activity[0].summary, "new reason") {
		t.Errorf("activity = %+v", e.activity)
	}
	if len(e.audit) != 1 || e.audit[0].Action != "deploy.activation_failed" {
		t.Errorf("audit = %+v", e.audit)
	}
}

func TestActivateDeploy_Refusals(t *testing.T) {
	for name, tc := range map[string]struct {
		setup  func(e *retryEnv) any
		status int
		want   func(e *retryEnv) string
	}{
		"superseded": {
			setup: func(e *retryEnv) any {
				id := e.deploy(StatusSucceeded, notLive())
				e.deploy(StatusSucceeded, notLive())
				return id
			},
			status: http.StatusConflict,
			want: func(e *retryEnv) string {
				current, err := e.store.CurrentDeployID(context.Background(), e.environment)
				if err != nil {
					e.t.Fatal(err)
				}
				return fmt.Sprintf("deploy %d", current)
			},
		},
		"deploy running": {
			setup: func(e *retryEnv) any {
				e.h.SetDeployLeases(heldElsewhere{})
				return e.deploy(StatusSucceeded, notLive())
			},
			status: http.StatusConflict,
			want:   func(*retryEnv) string { return ErrDeployInProgress.Error() },
		},
		"failed deploy": {
			setup:  func(e *retryEnv) any { return e.deploy(StatusFailed, nil) },
			status: http.StatusConflict,
		},
		"unknown id": {
			setup:  func(*retryEnv) any { return int64(1) << 60 },
			status: http.StatusNotFound,
		},
		"not an id": {
			setup:  func(*retryEnv) any { return "latest" },
			status: http.StatusBadRequest,
		},
		"no server configured": {
			setup: func(e *retryEnv) any {
				e.h.SetEnvironmentCacheFlush(nil)
				return e.deploy(StatusSucceeded, nil)
			},
			status: http.StatusServiceUnavailable,
			want:   func(*retryEnv) string { return "CONSOLE_PUPPET_SERVER_URL" },
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newRetryEnv(t)
			rec := e.retry(tc.setup(e))
			if rec.Code != tc.status {
				t.Errorf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body)
			}
			if tc.want != nil && !strings.Contains(rec.Body.String(), tc.want(e)) {
				t.Errorf("body = %s, want %q in it", rec.Body, tc.want(e))
			}
			if len(e.flush.urls) != 0 || len(e.bus.events) != 0 || len(e.activity) != 0 {
				t.Error("a refused retry did something")
			}
		})
	}
}

// The route's action is a wildcard, so another one must not retry, and a
// source named "activate" must still reach its webhook.
func TestActivateDeploy_RoutesNextToTheWebhooks(t *testing.T) {
	e := newRetryEnv(t)
	id := e.deploy(StatusSucceeded, notLive())
	mux := http.NewServeMux()
	e.h.Register(mux, func(_ string, next http.HandlerFunc) http.HandlerFunc { return next })
	for path, want := range map[string]int{
		fmt.Sprintf("/api/v1/code-deploys/%d/other", id): http.StatusNotFound,
		"/api/v1/code-deploys/webhook/activate":          http.StatusUnauthorized,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code != want {
			t.Errorf("%s: status = %d, want %d", path, rec.Code, want)
		}
	}
	if len(e.flush.urls) != 0 {
		t.Error("something was activated")
	}
}

// A failed deploy after it changes nothing on disk, so the earlier
// success is still the one to retry.
func TestActivateDeploy_AFailedDeployDoesNotSupersede(t *testing.T) {
	e := newRetryEnv(t)
	id := e.deploy(StatusSucceeded, notLive())
	e.deploy(StatusFailed, nil)
	if !e.get(id).Current {
		t.Error("the latest successful deploy is not current")
	}
	if rec := e.retry(id); rec.Code != http.StatusOK {
		t.Errorf("status = %d: %s", rec.Code, rec.Body)
	}
}

func TestListDeploys_ActivationFieldsAndFilter(t *testing.T) {
	e := newRetryEnv(t)
	live := &ActivationDetail{Servers: []ServerResult{{Server: retryServer, URL: retryServer, Result: ServerAccepted}}}
	unknown := e.deploy(StatusSucceeded, nil)
	liveID := e.deploy(StatusSucceeded, live)
	notLiveID := e.deploy(StatusSucceeded, notLive())
	failed := e.deploy(StatusFailed, nil)

	list := func(query string) (int, map[int64]map[string]any) {
		rec := httptest.NewRecorder()
		e.h.listDeploys(rec, httptest.NewRequest(http.MethodGet, "/api/v1/code-deploys?pageSize=100&"+query, nil))
		var page struct {
			Items []map[string]any `json:"items"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &page)
		mine := map[int64]map[string]any{}
		for _, d := range page.Items {
			if d["environment"] == e.environment {
				mine[int64(d["id"].(float64))] = d
			}
		}
		return rec.Code, mine
	}

	_, all := list("")
	for id, want := range map[int64]any{unknown: nil, liveID: "live", notLiveID: "not_live", failed: nil} {
		got, present := all[id]["activation"]
		if !present || got != want {
			t.Errorf("deploy %d: activation = %v (present: %v), want %v", id, got, present, want)
		}
		if current := all[id]["current"]; current != (id == notLiveID) {
			t.Errorf("deploy %d: current = %v", id, current)
		}
	}
	if all[notLiveID]["status"] != StatusSucceeded {
		t.Errorf("status = %v: it must not change", all[notLiveID]["status"])
	}
	for query, want := range map[string]int64{"activation=live": liveID, "activation=not_live": notLiveID, "activation=unknown": unknown} {
		if _, got := list(query); len(got) != 1 || got[want] == nil {
			t.Errorf("%s returned %v, want only deploy %d", query, got, want)
		}
	}
	if code, _ := list("activation=maybe"); code != http.StatusBadRequest {
		t.Errorf("an unknown activation was answered %d, want 400", code)
	}

	summaries, err := e.store.DeploySummaryBySource(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(summaries[DefaultSourceName].NotLive, func(n NotLiveEnvironment) bool {
		return n.Environment == e.environment && n.DeployID == notLiveID && n.Detail.Servers[0].Reason == "old reason"
	}) {
		t.Errorf("the repository does not report %s as not live: %+v", e.environment, summaries[DefaultSourceName].NotLive)
	}
}

// A real deploy records what the server answered, manual and webhook
// alike, and still succeeds.
func TestDeploys_RecordWhetherTheyAreLive(t *testing.T) {
	h, _, recorded, _ := realHandlers(t, t.TempDir())
	h.webhookSecret = "secret"
	h.webhookWait = time.Minute
	rf := &recordingFlush{fail: map[string]error{retryServer: Refused(errors.New("no rule"))}}
	h.SetEnvironmentCacheFlush(&EnvironmentCacheFlush{Primary: retryServer, Flush: rf.flush})

	manual := httptest.NewRecorder()
	h.triggerDeploy(manual, httptest.NewRequest(http.MethodPost, "/api/v1/code-deploys", nil))
	webhook := httptest.NewRecorder()
	h.webhookDeploy(webhook, signedWebhookRequest(t, "/api/v1/code-deploys/webhook", "secret", `{"ref":"refs/heads/production"}`))

	for name, rec := range map[string]*httptest.ResponseRecorder{"manual": manual, "webhook": webhook} {
		var got Deploy
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, %v: %s", name, rec.Code, err, rec.Body)
		}
		if got.Status != StatusSucceeded || activationOf(got) != ActivationNotLive || got.ActivationDetail.Servers[0].Result != ServerRefused {
			t.Errorf("%s: deploy = %+v, want succeeded but not live, refused", name, got)
		}
	}
	if !slices.ContainsFunc(*recorded, func(a recordedActivity) bool {
		return a.action == "deploy.cache_flush_failed" && strings.Contains(a.summary, "no rule")
	}) {
		t.Errorf("activity = %+v", *recorded)
	}
}
