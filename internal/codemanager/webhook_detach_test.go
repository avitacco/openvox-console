package codemanager

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/messaging"
)

// slowG10K writes a stand-in for g10k that takes d and then fails the
// ordinary way, with exit status 1. A deploy that runs to the end records
// "exit status 1"; one killed part-way records "signal: killed".
func slowG10K(t *testing.T, d time.Duration) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "g10k")
	script := fmt.Sprintf("#!/bin/sh\nsleep %.1f\nexit 1\n", d.Seconds())
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func slowWebhookHandlers(t *testing.T, g10k string, wait time.Duration) *Handlers {
	t.Helper()
	bus, err := messaging.Start()
	if err != nil {
		t.Fatalf("messaging.Start() error: %v", err)
	}
	t.Cleanup(bus.Close)
	deployer := NewDeployer(Config{
		G10KBinPath: g10k,
		Sources:     Sources{{Name: DefaultSourceName, Remote: "file:///srv/control.git"}},
		CodeDirPath: t.TempDir(),
	})
	h := NewHandlers(
		deployer, testStore(t), bus, "secret", slog.New(slog.NewTextHandler(io.Discard, nil)),
		func(*http.Request, string, string) {}, noopActor,
		noopRecordAudit, noopRecordAudit,
	)
	h.webhookWait = wait
	return h
}

// A deploy outlasting the git host's patience is answered 202 and keeps
// running after the git host has hung up, instead of being killed with
// the request.
func TestWebhookDeploy_OutlivesTheRequest(t *testing.T) {
	h := slowWebhookHandlers(t, slowG10K(t, 1500*time.Millisecond), 200*time.Millisecond)

	ref := fmt.Sprintf("detach-%d", time.Now().UnixNano())
	body := fmt.Sprintf(`{"ref":"refs/heads/production","after":%q}`, ref)
	ctx, hangUp := context.WithCancel(context.Background())
	req := signedWebhookRequest(t, "/api/v1/code-deploys/webhook", "secret", body).WithContext(ctx)

	rec := httptest.NewRecorder()
	h.webhookDeploy(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 for a deploy still running; body: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"production"`) {
		t.Errorf("202 body does not name the environment: %s", rec.Body)
	}
	// The git host gives up, as GitHub does after 10 seconds.
	hangUp()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		deploys, _, err := h.store.ListDeploys(context.Background(), 1, 5, DeployFilter{Ref: ref})
		if err != nil {
			t.Fatal(err)
		}
		if len(deploys) == 1 && deploys[0].Status != StatusRunning {
			d := deploys[0]
			if d.Status != StatusFailed || !strings.Contains(d.ErrorDetail, "exit status 1") {
				t.Fatalf("deploy = %s (%q), want it to have run to g10k's own exit status 1, not been killed", d.Status, d.ErrorDetail)
			}
			if d.TriggeredBy != "webhook" {
				t.Errorf("triggered by %q, want webhook", d.TriggeredBy)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the detached deploy was never recorded as finished")
}

// A deploy that finishes inside the wait is answered with its outcome,
// as before.
func TestWebhookDeploy_FastDeployAnsweredDirectly(t *testing.T) {
	h := slowWebhookHandlers(t, slowG10K(t, 0), 5*time.Second)
	body := fmt.Sprintf(`{"ref":"refs/heads/production","after":"fast-%d"}`, time.Now().UnixNano())
	rec := httptest.NewRecorder()
	h.webhookDeploy(rec, signedWebhookRequest(t, "/api/v1/code-deploys/webhook", "secret", body))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502 for a deploy that failed within the wait; body: %s", rec.Code, rec.Body)
	}
}
