package taskcatalog

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCatalog(t *testing.T) {
	recorded, err := os.ReadFile("../preview/testdata/cat-feature_x.json")
	if err != nil {
		t.Fatal(err)
	}
	var sent map[string]any
	c := newTLSClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != CatalogPath {
			t.Errorf("request = %s %s", r.Method, r.URL)
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		_, _ = w.Write(recorded)
	}))
	got, err := c.Catalog(context.Background(), CatalogRequest{
		Certname: "n1.test", Environment: "feature_x",
		Facts: map[string]any{"os": "x"}, Trusted: map[string]any{"certname": "n1.test"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Nothing may be stored, and the environment must be the one asked for.
	if p := sent["persistence"].(map[string]any); p["facts"] != false || p["catalog"] != false {
		t.Errorf("persistence = %v", p)
	}
	if sent["options"].(map[string]any)["prefer_requested_environment"] != true {
		t.Errorf("options = %v", sent["options"])
	}
	if sent["trusted_facts"].(map[string]any)["values"].(map[string]any)["certname"] != "n1.test" {
		t.Errorf("trusted_facts = %v", sent["trusted_facts"])
	}
	found := false
	for _, r := range got.Resources {
		if r.Type == "User" && r.Title == "app" {
			found = len(r.Sensitive) == 1 && r.Sensitive[0] == "password"
		}
	}
	if !found || len(got.Edges) == 0 {
		t.Errorf("catalog not decoded: %d resources, %d edges, sensitive found %v", len(got.Resources), len(got.Edges), found)
	}
}

func TestCatalog_Failures(t *testing.T) {
	status, body := 500, ""
	c := newTLSClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	compile := func() error {
		_, err := c.Catalog(context.Background(), CatalogRequest{Certname: "n1", Environment: "x"})
		return err
	}

	body = "Internal Server Error: org.jruby.exceptions.RuntimeError: (PreformattedError) Evaluation Error: Unknown variable: 'a'. (file: /x/init.pp, line: 8, column: 101) on node n1.test"
	var ce *CompileError
	if err := compile(); !errors.As(err, &ce) || ce.Message != "Evaluation Error: Unknown variable: 'a'. (file: /x/init.pp, line: 8, column: 101)" {
		t.Errorf("compile error = %v", err)
	}
	body = "Internal Server Error: org.jruby.exceptions.RuntimeError: (EnvironmentNotFound) Could not find a directory environment named 'x' anywhere in the path: /e. Does the directory exist?"
	var nf *NotFoundError
	if err := compile(); !errors.As(err, &nf) || nf.Name != "x" {
		t.Errorf("missing environment = %v", err)
	}
	status = 403
	var fe *ForbiddenError
	if err := compile(); !errors.As(err, &fe) || fe.Path != CatalogPath {
		t.Errorf("403 = %v", err)
	}
	if err := c.CheckCatalogAccess(context.Background()); !errors.As(err, &fe) {
		t.Errorf("access check on 403 = %v", err)
	}
	status = 400
	if err := c.CheckCatalogAccess(context.Background()); err != nil {
		t.Errorf("access check when allowed = %v", err)
	}
	var ue *UnreachableError
	status = 503
	if err := compile(); !errors.As(err, &ue) {
		t.Errorf("503 = %v, want unreachable: it says nothing about the code", err)
	}
	if err := c.CheckCatalogAccess(context.Background()); !errors.As(err, &ue) {
		t.Errorf("access check on 503 = %v", err)
	}
	// What cannot be decoded is a catalog all the same: never quoted.
	status, body = 200, `{"catalog": {"environment":"x","resources": ["hunter2"]}}`
	if err := compile(); !errors.As(err, &ue) || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("bad catalog = %v", err)
	}
	body = `{"catalog": {"environment":"production"}}`
	if err := compile(); err == nil {
		t.Error("a catalog of another environment was accepted")
	}
	var none *Client
	if _, err := none.Catalog(context.Background(), CatalogRequest{}); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("nil client: %v", err)
	}
}

func TestCatalog_Limits(t *testing.T) {
	c := newTLSClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if r.Header.Get("Accept") == "" {
			t.Error("no Accept")
		}
		_, _ = io.WriteString(w, strings.Repeat(" ", 2000))
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(300 * time.Millisecond):
		}
	}))
	c.maxCatalog = 1000
	var large *CatalogTooLargeError
	if _, err := c.Catalog(context.Background(), CatalogRequest{Environment: "x"}); !errors.As(err, &large) {
		t.Errorf("oversized catalog: %v", err)
	}
	c.maxCatalog, c.compileTimeout = 1<<20, 50*time.Millisecond
	if _, err := c.Catalog(context.Background(), CatalogRequest{Environment: "x"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("slow compile: %v", err)
	}
}

func TestFileMetadata(t *testing.T) {
	c := newTLSClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("environment") != "feature_x" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		switch r.URL.EscapedPath() {
		case "/puppet/v3/file_metadata/modules/web/a%20b%3F":
			_, _ = io.WriteString(w, `{"checksum":{"type":"sha256","value":"{sha256}ab"},"type":"file"}`)
		default:
			w.WriteHeader(404)
			_, _ = io.WriteString(w, `{"message":"Not Found: Could not find file_metadata modules/web/none"}`)
		}
	}))
	got, err := c.FileMetadata(context.Background(), "feature_x", "modules/web/a b?")
	if err != nil || got != (FileMetadata{Type: "file", Checksum: "{sha256}ab"}) {
		t.Errorf("metadata = %+v, %v", got, err)
	}
	var nf *NotFoundError
	for _, path := range []string{"modules/web/none", "modules/../../v3/x", ""} {
		if _, err := c.FileMetadata(context.Background(), "feature_x", path); !errors.As(err, &nf) {
			t.Errorf("%q = %v, want not found", path, err)
		}
	}
}
