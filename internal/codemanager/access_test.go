package codemanager

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// syncBuffer lets a test read a log other goroutines write.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

// take returns what was logged since the last call.
func (s *syncBuffer) take() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.b.String()
	s.b.Reset()
	return out
}

func accessHandlers(flush *EnvironmentCacheFlush) (*Handlers, *syncBuffer) {
	log := &syncBuffer{}
	deployer := NewDeployer(Config{G10KBinPath: "/usr/bin/g10k", Sources: singleSource("file:///repo"), CodeDirPath: "/code"})
	h := NewHandlers(deployer, nil, nil, "", slog.New(slog.NewTextHandler(log, nil)),
		func(*http.Request, string, string) {}, noopActor, noopRecordAudit, noopRecordAudit)
	if flush != nil {
		h.SetEnvironmentCacheFlush(flush)
	}
	return h, log
}

func TestCheckAccess_OnlyAsksAboutTheReservedEnvironment(t *testing.T) {
	rf := &recordingFlush{}
	h, log := accessHandlers(&EnvironmentCacheFlush{Primary: retryServer, Servers: servers("compile1"), Flush: rf.flush})
	h.CheckAccess(context.Background())
	if len(rf.envs) != 2 || rf.envs[0] != "openvox_console_access_check" || rf.envs[1] != "openvox_console_access_check" {
		t.Errorf("asked about %v: a real environment's code would be dropped", rf.envs)
	}
	if !h.Access().OK() || h.Access().CheckedAt == nil {
		t.Errorf("access = %+v", h.Access())
	}
	if out := log.take(); strings.Contains(out, "WARN") {
		t.Errorf("warned with nothing wrong: %s", out)
	}
}

func TestCheckAccess_TellsRefusedFromUnreachableAndRecovers(t *testing.T) {
	rf := &recordingFlush{fail: map[string]error{
		retryServer:             Refused(errors.New("not allowed")),
		"https://compile1:8140": errors.New("connection refused on port 50001"),
	}}
	h, log := accessHandlers(&EnvironmentCacheFlush{Primary: retryServer, Servers: servers("compile1"), Flush: rf.flush})

	h.CheckAccess(context.Background())
	got := h.Access().Servers
	if len(got) != 2 || got[0].Result != ServerRefused || got[1].Result != ServerUnreachable {
		t.Fatalf("servers = %+v", got)
	}
	out := log.take()
	for _, want := range []string{
		"does not let the console clear its environment cache", "server=" + retryServer, "auth.conf",
		"could not reach a Puppet server", "server=compile1",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q:\n%s", want, out)
		}
	}

	// The same findings are not logged again, however they are worded.
	rf.fail["https://compile1:8140"] = errors.New("connection refused on port 50002")
	h.CheckAccess(context.Background())
	if out := log.take(); out != "" {
		t.Errorf("logged the same findings twice: %s", out)
	}
	if !strings.Contains(h.Access().Servers[1].Reason, "50002") {
		t.Error("the current reason is not kept")
	}

	rf.fail = nil
	h.CheckAccess(context.Background())
	if !h.Access().OK() {
		t.Errorf("access = %+v after recovery", h.Access())
	}
	if out := log.take(); strings.Contains(out, "WARN") || !strings.Contains(out, "every Puppet server lets the console") {
		t.Errorf("log after recovery: %s", out)
	}
}

func TestCheckAccess_NoServerConfigured(t *testing.T) {
	h, log := accessHandlers(nil)
	h.CheckAccess(context.Background())
	if h.Access().NotConfigured != "CONSOLE_PUPPET_SERVER_URL" {
		t.Errorf("access = %+v", h.Access())
	}
	if out := log.take(); !strings.Contains(out, "WARN") || !strings.Contains(out, "CONSOLE_PUPPET_SERVER_URL") || !strings.Contains(out, "restart") {
		t.Errorf("log = %s", out)
	}
}

func TestCheckAccess_LookupFailureIsLogged(t *testing.T) {
	h, log := accessHandlers(&EnvironmentCacheFlush{Primary: retryServer, Flush: (&recordingFlush{}).flush,
		Servers: func(context.Context) ([]string, error) { return nil, errors.New("openvoxdb is down") }})
	h.CheckAccess(context.Background())
	if out := log.take(); !strings.Contains(out, "openvoxdb is down") {
		t.Errorf("log = %s", out)
	}
}

func TestRunAccessChecks_IntervalsAndRecheck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rf := &recordingFlush{}
		h, _ := accessHandlers(&EnvironmentCacheFlush{Primary: retryServer, Flush: rf.flush})
		checks := func() int { return len(rf.sorted()) }
		ctx, cancel := context.WithCancel(context.Background())
		go h.RunAccessChecks(ctx)

		synctest.Wait()
		if checks() != 1 {
			t.Fatalf("%d checks at startup, want 1", checks())
		}
		time.Sleep(time.Hour + time.Second)
		synctest.Wait()
		if checks() != 2 {
			t.Errorf("%d checks after an hour, want 2", checks())
		}
		rf.mu.Lock()
		rf.fail = map[string]error{retryServer: Refused(errors.New("no"))}
		rf.mu.Unlock()
		h.access.note(ActivationDetail{})
		synctest.Wait()
		if checks() != 3 || len(h.Access().Servers) != 1 {
			t.Errorf("%d checks after asking for one, want 3", checks())
		}
		time.Sleep(accessRecheckInterval + time.Second)
		synctest.Wait()
		if checks() != 4 {
			t.Errorf("%d checks, want a sooner one while a server refuses", checks())
		}
		cancel()
		synctest.Wait()
	})
}

// Startup calls it in a goroutine; what matters is that a hanging server
// neither blocks readers of the result nor holds a check for ever.
func TestRunAccessChecks_AHangingServerBlocksNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _ := accessHandlers(&EnvironmentCacheFlush{Primary: retryServer,
			Flush: func(ctx context.Context, _, _ string) error { <-ctx.Done(); return ctx.Err() }})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go h.RunAccessChecks(ctx)
		synctest.Wait()
		if h.Access().CheckedAt != nil {
			t.Error("a check that is still running is reported as finished")
		}
		time.Sleep(environmentCacheFlushTimeout + time.Second)
		synctest.Wait()
		if s := h.Access().Servers; len(s) != 1 || s[0].Result != ServerUnreachable {
			t.Errorf("servers = %+v, want it unreachable", s)
		}
	})
}

func TestRunAccessChecks_NotWithoutCodeDeployment(t *testing.T) {
	rf := &recordingFlush{}
	h := NewHandlers(NewDeployer(Config{}), nil, nil, "", slog.New(slog.DiscardHandler), nil, nil, nil, nil)
	h.SetEnvironmentCacheFlush(&EnvironmentCacheFlush{Primary: retryServer, Flush: rf.flush})
	h.RunAccessChecks(context.Background()) // returns at once
	if len(rf.urls) != 0 {
		t.Errorf("asked %v", rf.urls)
	}
}

func TestGetAccess(t *testing.T) {
	h, _ := accessHandlers(&EnvironmentCacheFlush{Primary: retryServer,
		Flush: (&recordingFlush{fail: map[string]error{retryServer: Refused(errors.New("not allowed"))}}).flush})
	h.CheckAccess(context.Background())
	rec := httptest.NewRecorder()
	h.getAccess(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	var got struct {
		CheckedAt string         `json:"checkedAt"`
		Servers   []ServerResult `json:"servers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.CheckedAt == "" || len(got.Servers) != 1 || got.Servers[0].Result != ServerRefused || got.Servers[0].Server != retryServer {
		t.Errorf("answer = %s", rec.Body)
	}
}
