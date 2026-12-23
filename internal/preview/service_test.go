package preview

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/voxpupuli/enterprise-console/internal/auditlog"
	"github.com/voxpupuli/enterprise-console/internal/nodescope"
	"github.com/voxpupuli/enterprise-console/internal/orchestrator"
	"github.com/voxpupuli/enterprise-console/internal/taskcatalog"
	"github.com/voxpupuli/enterprise-console/internal/testdb"
)

// fakeServer compiles with a function and counts.
type fakeServer struct {
	compile func(ctx context.Context, certname, env string) (*taskcatalog.Catalog, error)
	files   map[string]string // "env/path" -> checksum, "dir" for a directory
	access  error

	mu            sync.Mutex
	now, most     int
	compiles      int
	perNode       map[string]int
	metadataCalls int
}

func (f *fakeServer) Environments(context.Context) ([]string, error) {
	return []string{"production", "feature_x"}, nil
}
func (f *fakeServer) CheckCatalogAccess(context.Context) error { return f.access }

func (f *fakeServer) Catalog(ctx context.Context, req taskcatalog.CatalogRequest) (*taskcatalog.Catalog, error) {
	if req.Facts["os"] != "x" || req.Facts["trusted"] != nil || req.Trusted["certname"] != req.Certname {
		return nil, fmt.Errorf("facts %v, trusted %v", req.Facts, req.Trusted)
	}
	f.mu.Lock()
	f.compiles++
	f.now++
	f.most = max(f.most, f.now)
	if f.perNode == nil {
		f.perNode = map[string]int{}
	}
	f.perNode[req.Certname]++
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.now--
		f.mu.Unlock()
	}()
	return f.compile(ctx, req.Certname, req.Environment)
}

func (f *fakeServer) FileMetadata(_ context.Context, environment, path string) (taskcatalog.FileMetadata, error) {
	f.mu.Lock()
	f.metadataCalls++
	f.mu.Unlock()
	switch sum := f.files[environment+"/"+path]; sum {
	case "":
		return taskcatalog.FileMetadata{}, &taskcatalog.NotFoundError{Kind: "file", Name: path}
	case "dir":
		return taskcatalog.FileMetadata{Type: "directory", Checksum: "{ctime}" + environment}, nil
	default:
		return taskcatalog.FileMetadata{Type: "file", Checksum: sum}, nil
	}
}

func (f *fakeServer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.compiles
}

type harness struct {
	t       *testing.T
	pool    *pgxpool.Pool
	service *Service
	server  *fakeServer
	log     *bytes.Buffer
	mu      sync.Mutex
	audited []string
	stop    context.CancelFunc
}

// scratch gives each test its own database: only one preview runs at a
// time in one.
func newHarness(t *testing.T, server *fakeServer, concurrency int) *harness {
	t.Helper()
	pool := testdb.ScratchPool(t)
	return harnessOn(t, pool, server, concurrency)
}

func harnessOn(t *testing.T, pool *pgxpool.Pool, server *fakeServer, concurrency int) *harness {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	h := &harness{t: t, pool: pool, server: server, log: &bytes.Buffer{}, stop: stop}
	group := func(_ context.Context, id int64) (string, []string, error) {
		var nodes []string
		for i := range id {
			nodes = append(nodes, fmt.Sprintf("n%04d", i))
		}
		return "Web", nodes, nil
	}
	h.service = NewService(ctx, Config{
		Store: NewStore(pool), Server: server, Concurrency: concurrency,
		Targets: orchestrator.NewTargetResolver(nil, group),
		Facts: func(_ context.Context, certname string) (map[string]any, error) {
			if strings.HasPrefix(certname, "nofacts") {
				return nil, nil
			}
			return map[string]any{"os": "x", "trusted": map[string]any{"certname": certname}}, nil
		},
		// Three sets of node groups, by the last digit.
		GroupSets: func(_ context.Context, nodes []string) (map[string]string, error) {
			out := map[string]string{}
			for _, n := range nodes {
				out[n] = fmt.Sprint(n[len(n)-1] % 3)
			}
			return out, nil
		},
		Audit: func(e auditlog.Event) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.audited = append(h.audited, e.Action+" by "+e.Actor)
		},
		Logger: slog.New(slog.NewTextHandler(h.log, nil)),
	})
	h.service.claimEvery, h.service.beatEvery = 10*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { stop(); h.service.Wait() })
	return h
}

func (h *harness) start(target orchestrator.Target, sample bool) Preview {
	h.t.Helper()
	p, err := h.service.Start(context.Background(), Request{Base: "production", Candidate: "feature_x", Target: target, Sample: sample, Actor: "ann", Scope: nodescope.Everything()})
	if err != nil {
		h.t.Fatal(err)
	}
	return p
}

func (h *harness) wait(id int64, done func(Detail) bool) Detail {
	h.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		d, err := h.service.cfg.Store.Get(context.Background(), id, nodescope.Everything())
		if err != nil {
			h.t.Fatal(err)
		}
		if done(d) {
			return d
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("preview %d is still %+v", id, d.Preview)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func ended(d Detail) bool { return d.Status != StatusQueued && d.Status != StatusRunning }

func nodes(names ...string) orchestrator.Target { return orchestrator.Target{Nodes: names} }
func group(n int64) orchestrator.Target         { return orchestrator.Target{Group: &n} }

// same compiles the same catalog everywhere.
func same(_ context.Context, _, env string) (*taskcatalog.Catalog, error) {
	return cat(env, res("Service", "web", params{"ensure": "running"})), nil
}

func TestPreview_Outcomes(t *testing.T) {
	const secret = "hunter2-very-secret"
	compiles := 0
	var mu sync.Mutex
	server := &fakeServer{
		files: map[string]string{
			"production/modules/m/a": "1", "feature_x/modules/m/a": "2",
			"production/modules/m/same": "1", "feature_x/modules/m/same": "1",
			"production/modules/m/gone": "1",
			"production/modules/m/dir":  "dir", "feature_x/modules/m/dir": "dir",
		},
		compile: func(_ context.Context, certname, env string) (*taskcatalog.Catalog, error) {
			fail := func(m string) (*taskcatalog.Catalog, error) { return nil, &taskcatalog.CompileError{Message: m} }
			candidate := env == "feature_x"
			switch certname {
			case "broken":
				if candidate {
					return fail("Unknown variable near " + secret)
				}
			case "failing":
				return fail("Could not find class")
			case "repaired":
				if !candidate {
					return fail("Old mistake")
				}
			case "file":
				return cat(env, res("File", "/a", params{"source": "puppet:///modules/m/a"}),
					res("File", "/same", params{"source": "puppet:///modules/m/same"}),
					res("File", "/gone", params{"source": []any{"puppet:///modules/m/none", "puppet:///modules/m/gone"}}),
					res("File", "/dir", params{"source": "puppet:///modules/m/dir", "recurse": true})), nil
			case "random":
				mu.Lock()
				defer mu.Unlock()
				compiles++
				return cat(env, res("Notify", "r", params{"message": fmt.Sprint(compiles)})), nil
			case "changed1", "changed2":
				if candidate {
					return cat(env, res("Service", "web", params{"ensure": "stopped"}), res("User", "u", params{"password": secret + "2"}, "password")), nil
				}
			}
			return cat(env, res("Service", "web", params{"ensure": "running"}), res("User", "u", params{"password": secret}, "password")), nil
		},
	}
	h := newHarness(t, server, 4)
	p := h.start(nodes("random", "broken", "failing", "repaired", "file", "changed1", "changed2", "plain", "nofacts"), false)
	d := h.wait(p.ID, ended)
	h.service.Wait()

	want := Counts{Broken: 1, Changed: 3, Unchanged: 2, Repaired: 1, Failing: 1, Error: 1, Total: 9}
	if d.Status != StatusFinished || d.Counts != want {
		t.Errorf("status %s, counts %+v, want %+v", d.Status, d.Counts, want)
	}
	if g := d.Groups[0]; g.Outcome != OutcomeBroken || g.Nodes[0] != "broken" || g.Error != "Unknown variable near "+hiddenText {
		t.Errorf("the broken node is not first, with its message: %+v", g)
	}
	if g := d.Groups[1]; g.Outcome != OutcomeChanged || fmt.Sprint(g.Nodes) != "[changed1 changed2]" || g.Resources != 2 {
		t.Errorf("two nodes with one change are not one group: %+v", g)
	}
	if len(d.Unstable) != 1 || d.Unstable[0] != (Unstable{"Notify", "r", "message"}) {
		t.Errorf("unstable = %+v", d.Unstable)
	}
	if fmt.Sprint(d.ContentsNotCompared) != "[/dir]" {
		t.Errorf("not compared = %v", d.ContentsNotCompared)
	}
	raw, err := h.service.cfg.Store.Diff(context.Background(), p.ID, d.Groups[2].Digest, nodescope.Of("file"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); got != `{"resources":[{"type":"File","title":"/a","change":"changed","contents":"changed"},{"type":"File","title":"/gone","change":"changed","contents":"missing"}]}` {
		t.Errorf("file difference = %s", got)
	}
	if h.log.Len() > 0 {
		t.Errorf("logged: %s", h.log)
	}

	// The secret is in no column of any row.
	for _, table := range []string{"change_previews", "change_preview_diffs", "change_preview_nodes"} {
		var n int
		if err := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM `+table+` t WHERE t::text LIKE '%hunter2%'`).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s holds the secret in %d row(s) (%v)", table, n, err)
		}
	}
	if got := fmt.Sprint(h.audited); got != "[preview.started by ann preview.finished by ann]" {
		t.Errorf("audited %s", got)
	}

	// A reader limited to one node sees only it, and no other difference.
	limited, err := h.service.cfg.Store.Get(context.Background(), p.ID, nodescope.Of("changed1", "elsewhere"))
	if err != nil || limited.Counts != (Counts{Changed: 1, Total: 1}) || !limited.NodesHidden || len(limited.Unstable)+len(limited.ContentsNotCompared) != 0 {
		t.Errorf("limited reader sees %+v (%v)", limited, err)
	}
	if _, err := h.service.cfg.Store.Diff(context.Background(), p.ID, d.Groups[0].Digest, nodescope.Of("changed1")); !errors.Is(err, ErrNotFound) {
		t.Errorf("limited reader reads another node's difference: %v", err)
	}
	if _, err := h.service.cfg.Store.Get(context.Background(), p.ID, nodescope.Of("elsewhere")); !errors.Is(err, ErrNotFound) {
		t.Errorf("a reader of none of its nodes: %v", err)
	}
	if list, err := h.service.cfg.Store.List(context.Background(), nodescope.Of("elsewhere"), 0, 10); err != nil || len(list) != 0 {
		t.Errorf("and it is in their list: %+v %v", list, err)
	}
}

func TestPreview_ConcurrencyAndCompileCount(t *testing.T) {
	// Compiles wait for each other until four have met, so that the most at
	// once does not depend on how busy the machine is, and then linger, so
	// that a fifth would be seen.
	var inside atomic.Int32
	met := make(chan struct{})
	var once sync.Once
	server := &fakeServer{compile: func(ctx context.Context, n, env string) (*taskcatalog.Catalog, error) {
		if inside.Add(1) == 4 {
			once.Do(func() { close(met) })
		}
		defer inside.Add(-1)
		select {
		case <-met:
		case <-time.After(5 * time.Second):
		}
		time.Sleep(3 * time.Millisecond)
		c, _ := same(ctx, n, env)
		c.Resources = append(c.Resources, res("File", "/f", params{"source": "puppet:///modules/m/f"}))
		return c, nil
	}, files: map[string]string{"production/modules/m/f": "1", "feature_x/modules/m/f": "1"}}
	h := newHarness(t, server, 4)
	d := h.wait(h.start(group(60), false).ID, ended)
	if d.Counts.Unchanged != 60 {
		t.Errorf("counts = %+v", d.Counts)
	}
	if server.most != 4 {
		t.Errorf("compiled %d at once, want 4", server.most)
	}
	if server.compiles != 2*60+checkNodes {
		t.Errorf("%d compiles, want two per node and %d checks", server.compiles, checkNodes)
	}
	if server.metadataCalls != 2 {
		t.Errorf("asked %d times for one file in two environments", server.metadataCalls)
	}
}

func TestPreview_SampleAndLimits(t *testing.T) {
	h := newHarness(t, &fakeServer{compile: same}, 4)
	_, err := h.service.Start(context.Background(), Request{Base: "production", Candidate: "feature_x", Target: group(2001), Scope: nodescope.Everything()})
	var no *RefusedError
	if !errors.As(err, &no) || no.Reason != ReasonTooMany || !strings.Contains(no.Message, "sample") {
		t.Errorf("2001 nodes: %v", err)
	}
	d := h.wait(h.start(group(2001), true).ID, ended)
	if d.Counts.Total != 3 || d.SampledFrom != 2001 || d.Source.GroupName != "Web" {
		t.Errorf("sample = %+v", d.Preview)
	}
	for name, req := range map[string]Request{
		"not deployed": {Base: "production", Candidate: "nosuch"},
		"the same":     {Base: "production", Candidate: "production"},
	} {
		req.Target, req.Scope = nodes("a"), nodescope.Everything()
		if _, err := h.service.Start(context.Background(), req); !errors.As(err, &no) || no.Reason != ReasonEnvironment {
			t.Errorf("%s: %v", name, err)
		}
	}
	h.server.access = &taskcatalog.ForbiddenError{Path: taskcatalog.CatalogPath}
	if _, err := h.service.Start(context.Background(), Request{Base: "production", Candidate: "feature_x", Target: nodes("a"), Scope: nodescope.Everything()}); !errors.As(err, &no) || no.Reason != ReasonForbidden {
		t.Errorf("without the rule: %v", err)
	}
	// A caller who may not act on the node hears that first, whatever the
	// server allows.
	var outside *orchestrator.OutOfScopeError
	if _, err := h.service.Start(context.Background(), Request{Base: "production", Candidate: "nosuch", Target: nodes("a")}); !errors.As(err, &outside) {
		t.Errorf("outside the caller's scope: %v", err)
	}
	if a := h.service.Availability(context.Background()); a.Available || a.Reason != ReasonForbidden || len(a.Environments) != 0 {
		t.Errorf("availability = %+v", a)
	}
	var count int
	_ = h.pool.QueryRow(context.Background(), `SELECT count(*) FROM change_previews`).Scan(&count)
	if count != 1 {
		t.Errorf("%d previews recorded, want only the one that started", count)
	}
}

// block compiles once released.
func block(release <-chan struct{}) func(context.Context, string, string) (*taskcatalog.Catalog, error) {
	return func(ctx context.Context, n, env string) (*taskcatalog.Catalog, error) {
		select {
		case <-release:
			return same(ctx, n, env)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func TestPreview_QueueAndCancelAcrossInstances(t *testing.T) {
	release := make(chan struct{})
	first := newHarness(t, &fakeServer{compile: block(release)}, 2)
	second := harnessOn(t, first.pool, &fakeServer{compile: same}, 2)

	a := first.start(group(20), false)
	first.wait(a.ID, func(d Detail) bool { return d.Status == StatusRunning && first.server.count() == 2 })
	b := second.start(group(3), false)
	time.Sleep(60 * time.Millisecond)
	if d := second.wait(b.ID, func(Detail) bool { return true }); d.Status != StatusQueued || second.server.count() != 0 {
		t.Fatalf("the second preview is %s with %d compiles while the first runs", d.Status, second.server.count())
	}

	// Cancelled through the instance that is not running it.
	if err := second.service.Cancel(context.Background(), a.ID, "bob", nodescope.Everything()); err != nil {
		t.Fatal(err)
	}
	second.wait(b.ID, func(d Detail) bool { return d.Status == StatusFinished })
	first.service.Wait()
	if d := first.wait(a.ID, ended); d.Status != StatusCancelled || d.Counts.Pending != 20 {
		t.Errorf("cancelled preview = %+v", d.Preview)
	}
	if n := first.server.count(); n != 2 {
		t.Errorf("%d compiles, want none after the cancel", n)
	}
}

func TestPreview_CancelKeepsResults(t *testing.T) {
	release := make(chan struct{})
	slow := block(release)
	server := &fakeServer{compile: func(ctx context.Context, n, env string) (*taskcatalog.Catalog, error) {
		if n >= "n0010" {
			return slow(ctx, n, env)
		}
		return same(ctx, n, env)
	}}
	h := newHarness(t, server, 2)
	p := h.start(group(30), false)
	h.wait(p.ID, func(d Detail) bool { return d.Counts.Unchanged == 10 })
	if err := h.service.Cancel(context.Background(), p.ID, "bob", nodescope.Of("n0001")); !errors.Is(err, ErrNotYours) {
		t.Errorf("cancel by someone who sees one node: %v", err)
	}
	if err := h.service.Cancel(context.Background(), p.ID, "ann", nodescope.Of("n0001")); err != nil {
		t.Errorf("cancel by who started it: %v", err)
	}
	close(release)
	h.service.Wait()
	if d := h.wait(p.ID, ended); d.Status != StatusCancelled || d.Counts.Unchanged != 10 || d.Counts.Pending != 20 {
		t.Errorf("after the cancel: %+v", d.Preview)
	}
}

func TestPreview_ServerTrouble(t *testing.T) {
	down := &taskcatalog.UnreachableError{Err: errors.New("connection refused")}
	h := newHarness(t, &fakeServer{compile: func(context.Context, string, string) (*taskcatalog.Catalog, error) { return nil, down }}, 1)
	d := h.wait(h.start(group(50), false).ID, ended)
	if d.Status != StatusFailed || !strings.Contains(d.Error, "stopped answering") || d.Counts.Error > giveUpAfter {
		t.Errorf("server down: %+v", d.Preview)
	}

	// One slow node is only that node.
	h.server.compile = func(ctx context.Context, n, env string) (*taskcatalog.Catalog, error) {
		if n == "n0003" {
			return nil, &taskcatalog.UnreachableError{Err: context.DeadlineExceeded}
		}
		return same(ctx, n, env)
	}
	d = h.wait(h.start(group(10), false).ID, ended)
	if d.Status != StatusFinished || d.Counts.Error != 1 || d.Counts.Unchanged != 9 {
		t.Errorf("one slow node: %+v", d.Preview)
	}

	h.server.compile = func(context.Context, string, string) (*taskcatalog.Catalog, error) {
		return nil, &taskcatalog.ForbiddenError{Path: taskcatalog.CatalogPath}
	}
	if d = h.wait(h.start(group(10), false).ID, ended); d.Status != StatusFailed || !strings.Contains(d.Error, "no longer allows") {
		t.Errorf("rule removed midway: %+v", d.Preview)
	}
}

func TestPreview_StoppingAndReaping(t *testing.T) {
	ctx := context.Background()
	release := make(chan struct{})
	h := newHarness(t, &fakeServer{compile: block(release)}, 1)
	p := h.start(group(3), false)
	h.wait(p.ID, func(d Detail) bool { return d.Status == StatusRunning })
	h.stop()
	h.service.Wait()
	if d := h.wait(p.ID, func(Detail) bool { return true }); d.Status != StatusFailed || d.Error != silentReason {
		t.Errorf("after the console stopped: %+v", d.Preview)
	}

	// One that never got to say so is failed once it is silent, and only
	// then; it does not hold up the next.
	store := NewStore(h.pool)
	lost, err := store.Create(ctx, New{Base: "a", Candidate: "b", CreatedBy: "x", Nodes: []string{"n"}})
	if err != nil {
		t.Fatal(err)
	}
	if s, err := store.Claim(ctx, lost.ID); err != nil || s != StatusRunning {
		t.Fatalf("claim = %s %v", s, err)
	}
	next, _ := store.Create(ctx, New{Base: "a", Candidate: "b", CreatedBy: "x", Nodes: []string{"n"}})
	if s, _ := store.Claim(ctx, next.ID); s != StatusQueued {
		t.Errorf("next = %s while one runs", s)
	}
	age := func(d string) {
		if _, err := h.pool.Exec(ctx, `UPDATE change_previews SET heartbeat_at = now() - $1::interval WHERE id = $2`, d, lost.ID); err != nil {
			t.Fatal(err)
		}
	}
	age("9 minutes")
	if n, _ := store.Reap(ctx); n != 0 {
		t.Error("reaped after 9 minutes")
	}
	age("11 minutes")
	if s, _ := store.Claim(ctx, next.ID); s != StatusRunning {
		t.Errorf("next = %s after the lost one went silent", s)
	}
	// A result arriving after the end changes nothing.
	_ = store.Record(ctx, lost.ID, NodeResult{Certname: "n", Outcome: OutcomeUnchanged})
	if d, _ := store.Get(ctx, lost.ID, nodescope.Everything()); d.Status != StatusFailed || d.Counts.Pending != 1 {
		t.Errorf("lost = %+v", d.Preview)
	}

	// Kept for 30 days.
	for _, days := range []int{29, 31} {
		kept := days < 30
		if _, err := h.pool.Exec(ctx, `UPDATE change_previews SET created_at = now() - make_interval(days => $1) WHERE id = $2`, days, lost.ID); err != nil {
			t.Fatal(err)
		}
		if err := h.service.Tidy(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Get(ctx, lost.ID, nodescope.Everything()); (err == nil) != kept {
			t.Errorf("after %d days: %v", days, err)
		}
	}
	var left int
	_ = h.pool.QueryRow(ctx, `SELECT count(*) FROM change_preview_nodes WHERE preview_id = $1`, lost.ID).Scan(&left)
	if left != 0 {
		t.Error("its nodes were left behind")
	}
}

// A text JSONB would refuse is stored and read back.
func TestStore_OddText(t *testing.T) {
	ctx := context.Background()
	store := NewStore(testdb.ScratchPool(t))
	p, err := store.Create(ctx, New{Base: "a", Candidate: "b", CreatedBy: "x", Nodes: []string{"n", "m"}, Source: &Source{Kind: "query", Query: "nodes{}"}})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.Claim(ctx, p.ID)
	d := Compare(cat("a", res("S", "x\x00", params{"v": "a\x00\xff"})), cat("b", res("S", "x\x00", params{"v": "b\x00"})), nil).Diff()
	if err := store.Record(ctx, p.ID, NodeResult{Certname: "n", Outcome: OutcomeChanged, Diff: &d}); err != nil {
		t.Fatal(err)
	}
	if err := store.Record(ctx, p.ID, NodeResult{Certname: "m", Outcome: OutcomeFailing, Diff: &Diff{Error: "bad\x00 \xff"}}); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(ctx, p.ID, nodescope.Everything())
	if err != nil || len(got.Groups) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if raw, err := store.Diff(ctx, p.ID, got.Groups[0].Digest, nodescope.Everything()); err != nil || !json.Valid(raw) {
		t.Errorf("%s %v", raw, err)
	}
	if limited, _ := store.Get(ctx, p.ID, nodescope.Of("n")); limited.Source.Query != "" {
		t.Error("the query is shown to a reader who does not see every node")
	}
}

func TestHandlers(t *testing.T) {
	server := &fakeServer{compile: func(ctx context.Context, n, env string) (*taskcatalog.Catalog, error) {
		if env == "feature_x" {
			return cat(env, res("S", "web", params{"v": n})), nil
		}
		return cat(env), nil
	}}
	h := newHarness(t, server, 4)
	handlers := NewHandlers(h.service, func(*http.Request) string { return "ann" }, nil)
	mux := http.NewServeMux()
	handlers.Register(mux, func(permission string, next http.HandlerFunc) http.HandlerFunc {
		if permission != Permission {
			t.Errorf("a route is gated by %s", permission)
		}
		return next
	})
	canRead := true
	scope, read := nodescope.Everything(), nodescope.Everything()
	handlers.SetScope(func(*http.Request) (nodescope.Scope, error) { return scope, nil },
		func(*http.Request) (nodescope.Scope, bool, error) { return read, canRead, nil })
	call := func(method, path, body string) (int, map[string]any) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}

	if code, out := call("GET", "/api/v1/previews/availability", ""); code != 200 || out["available"] != true {
		t.Errorf("availability = %d %v", code, out)
	}
	code, out := call("POST", "/api/v1/previews", `{"base":"production","candidate":"feature_x","targets":["a1","b1"]}`)
	if code != http.StatusAccepted || out["status"] != StatusQueued {
		t.Fatalf("start = %d %v", code, out)
	}
	path := fmt.Sprintf("/api/v1/previews/%v", out["id"])
	h.wait(int64(out["id"].(float64)), ended)
	code, out = call("GET", path, "")
	if code != 200 || out["status"] != StatusFinished || out["counts"].(map[string]any)["changed"] != 2.0 {
		t.Errorf("get = %d %v", code, out)
	}
	digest := out["groups"].([]any)[0].(map[string]any)["digest"].(string)
	if code, out := call("GET", path+"/differences/"+digest, ""); code != 200 || out["resources"] == nil {
		t.Errorf("difference = %d %v", code, out)
	}
	if code, out := call("GET", "/api/v1/previews?limit=1", ""); code != 200 || len(out["items"].([]any)) != 1 {
		t.Errorf("list = %d %v", code, out)
	}
	if code, out := call("POST", "/api/v1/previews/targets", `{"group":7}`); code != 200 || out["count"] != 7.0 || out["sampleCount"] != 3.0 {
		t.Errorf("targets = %d %v", code, out)
	}

	// Limited to nodes they may both preview and read.
	scope, read = nodescope.Of("a1", "b1"), nodescope.Of("b1", "c1")
	if _, out := call("GET", path, ""); out["counts"].(map[string]any)["total"] != 1.0 || strings.Contains(fmt.Sprint(out), "a1") {
		t.Errorf("limited reader sees %v", out)
	}
	if code, out := call("POST", "/api/v1/previews", `{"base":"production","candidate":"feature_x","targets":["a1","hidden"]}`); code != http.StatusForbidden || out["outOfScope"] == nil {
		t.Errorf("a node outside = %d %v", code, out)
	}
	canRead = false
	for _, p := range []string{path, "/api/v1/previews", path + "/differences/" + digest} {
		if code, _ := call("GET", p, ""); code != http.StatusForbidden {
			t.Errorf("GET %s without nodes:read = %d", p, code)
		}
	}
	for body, reason := range map[string]string{
		`{"base":"production","candidate":"nosuch","targets":["a1"]}`: ReasonEnvironment,
		`{"base":"production","targets":["a1"]}`:                      ReasonEnvironment,
		`{"base":"production","candidate":"feature_x"}`:               ReasonTarget,
		`{"base":"production","candidate":"feature_x","group":0}`:     ReasonTarget,
	} {
		if code, out := call("POST", "/api/v1/previews", body); code != 400 || out["reason"] != reason {
			t.Errorf("%s = %d %v", body, code, out)
		}
	}
	server.access = &taskcatalog.ForbiddenError{Path: taskcatalog.CatalogPath}
	if code, out := call("POST", "/api/v1/previews", `{"base":"production","candidate":"feature_x","targets":["a1"]}`); code != 503 || out["reason"] != ReasonForbidden {
		t.Errorf("without the rule = %d %v", code, out)
	}
}
