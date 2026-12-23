package taskcatalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Compiling a catalog for a change preview (add-change-previews). The
// server's v4 catalog endpoint compiles for any node, environment and
// facts it is given and, with both persistence flags off, stores nothing.

// CatalogPath is the endpoint, which the server's stock auth.conf denies
// to everyone.
const CatalogPath = "/puppet/v4/catalog"

const (
	// compileTimeout bounds one compile.
	compileTimeout = 5 * time.Minute
	// maxCatalog bounds one catalog. A node with tens of thousands of
	// resources is well under it.
	maxCatalog = 64 << 20
	// metadataTimeout bounds one file metadata request.
	metadataTimeout = 30 * time.Second
)

// CatalogRequest is one catalog to compile.
type CatalogRequest struct {
	Certname    string
	Environment string
	Facts       map[string]any
	// Trusted is the node's trusted facts. The server takes them from
	// here only: without them $trusted is undefined, whatever Facts says.
	Trusted map[string]any
}

// Resource is one resource of a catalog. Tags, file and line are not
// kept: they say where the code is, not what it does.
type Resource struct {
	Type       string         `json:"type"`
	Title      string         `json:"title"`
	Exported   bool           `json:"exported"`
	Parameters map[string]any `json:"parameters"`
	// Sensitive names the parameters marked sensitive. Their values are
	// in Parameters in the clear.
	Sensitive []string `json:"sensitive_parameters"`
}

// Edge says that Source contains Target, each as Type[title].
type Edge struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

// Catalog is a compiled catalog. It holds the node's secrets in the
// clear: it is compared in memory, and never stored or logged.
type Catalog struct {
	Environment string     `json:"environment"`
	Resources   []Resource `json:"resources"`
	Edges       []Edge     `json:"edges"`
}

// CompileError is a catalog that does not compile, with what the server
// said about it.
type CompileError struct {
	Message string
}

func (e *CompileError) Error() string { return e.Message }

// CheckCatalogAccess reports whether the server lets the console compile
// catalogs, without compiling one: a *ForbiddenError when it does not. An
// empty request is refused as invalid only after it has been allowed.
func (c *Client) CheckCatalogAccess(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, metadataTimeout)
	defer cancel()
	status, _, err := c.postCatalog(ctx, []byte("{}"))
	if err != nil {
		return err
	}
	if status != http.StatusBadRequest && status != http.StatusOK {
		return &UnreachableError{Err: fmt.Errorf("POST %s: unexpected status %d", CatalogPath, status)}
	}
	return nil
}

// Catalog compiles a catalog and stores nothing. A catalog that does not
// compile is a *CompileError.
func (c *Client) Catalog(ctx context.Context, req CatalogRequest) (*Catalog, error) {
	facts, trusted := req.Facts, req.Trusted
	if facts == nil {
		facts = map[string]any{}
	}
	if trusted == nil {
		trusted = map[string]any{}
	}
	body, err := json.Marshal(map[string]any{
		"certname":      req.Certname,
		"environment":   req.Environment,
		"persistence":   map[string]bool{"facts": false, "catalog": false},
		"facts":         map[string]any{"values": facts},
		"trusted_facts": map[string]any{"values": trusted},
		// Otherwise classification chooses the environment, and both
		// sides of a preview would be the same one.
		"options": map[string]any{"prefer_requested_environment": true},
	})
	if err != nil {
		return nil, fmt.Errorf("encode catalog request: %w", err)
	}
	if c == nil {
		return nil, ErrNotConfigured
	}
	ctx, cancel := context.WithTimeout(ctx, c.compileTimeout)
	defer cancel()
	status, answer, err := c.postCatalog(ctx, body)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusInternalServerError:
		message := cleanCompileError(string(answer))
		if strings.Contains(message, "Could not find a directory environment named") {
			return nil, &NotFoundError{Kind: "environment", Name: req.Environment}
		}
		return nil, &CompileError{Message: message}
	default:
		return nil, &UnreachableError{Err: fmt.Errorf("POST %s: status %d", CatalogPath, status)}
	}
	var out struct {
		Catalog *Catalog `json:"catalog"`
	}
	dec := json.NewDecoder(bytes.NewReader(answer))
	// Tells 1 from 1.0, and keeps large integers whole.
	dec.UseNumber()
	// The decoder's error can quote the input, which is a catalog.
	if err := dec.Decode(&out); err != nil || out.Catalog == nil {
		return nil, &UnreachableError{Err: errors.New("the server's answer is not a catalog")}
	}
	if out.Catalog.Environment != req.Environment {
		return nil, &UnreachableError{Err: fmt.Errorf("the server compiled environment %q instead of %q", out.Catalog.Environment, req.Environment)}
	}
	return out.Catalog, nil
}

func (c *Client) postCatalog(ctx context.Context, body []byte) (int, []byte, error) {
	if c == nil {
		return 0, nil, ErrNotConfigured
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+CatalogPath, bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, &UnreachableError{Err: err}
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, c.maxCatalog+1))
	if err != nil {
		return 0, nil, &UnreachableError{Err: fmt.Errorf("read response: %w", err)}
	}
	if resp.StatusCode == http.StatusForbidden {
		return 0, nil, &ForbiddenError{Path: CatalogPath, Method: http.MethodPost}
	}
	if int64(len(answer)) > c.maxCatalog {
		return 0, nil, &CatalogTooLargeError{Limit: c.maxCatalog}
	}
	return resp.StatusCode, answer, nil
}

// CatalogTooLargeError is a catalog over the size this client reads.
type CatalogTooLargeError struct{ Limit int64 }

func (e *CatalogTooLargeError) Error() string {
	return fmt.Sprintf("the catalog is larger than %d MiB", e.Limit>>20)
}

// cleanCompileError removes the Java and Ruby wrapping from a compile
// error, and the "on node ..." at its end: many nodes broken by one
// mistake should read the same.
func cleanCompileError(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "Internal Server Error: ")
	if strings.HasPrefix(s, "org.jruby.") {
		if _, rest, ok := strings.Cut(s, ": "); ok {
			s = rest
		}
	}
	if strings.HasPrefix(s, "(") {
		if i := strings.Index(s, ") "); i > 0 && !strings.ContainsAny(s[1:i], " (") {
			s = s[i+2:]
		}
	}
	if i := strings.LastIndex(s, " on node "); i >= 0 && !strings.ContainsAny(s[i+len(" on node "):], " \n") {
		s = s[:i]
	}
	return s
}

// FileMetadata describes a file the server serves.
type FileMetadata struct {
	// Type is "file", "directory" or "link".
	Type string
	// Checksum is the content's, as "{sha256}..."; meaningful for a file.
	Checksum string
}

// FileMetadata reads the metadata of the file at path - a puppet:///
// source without its scheme, as "modules/ntp/ntp.conf" - as environment
// serves it. A file that is not there is a *NotFoundError.
func (c *Client) FileMetadata(ctx context.Context, environment, path string) (FileMetadata, error) {
	if c == nil {
		return FileMetadata{}, ErrNotConfigured
	}
	segments := strings.Split(path, "/")
	for i, s := range segments {
		if s == "" || s == "." || s == ".." {
			return FileMetadata{}, &NotFoundError{Kind: "file", Name: path}
		}
		segments[i] = url.PathEscape(s)
	}
	ctx, cancel := context.WithTimeout(ctx, metadataTimeout)
	defer cancel()
	var out struct {
		Type     string `json:"type"`
		Checksum struct {
			Value string `json:"value"`
		} `json:"checksum"`
	}
	err := c.get(ctx, "/puppet/v3/file_metadata/"+strings.Join(segments, "/"), url.Values{
		"environment": {environment}, "links": {"follow"}, "checksum_type": {"sha256"}, "source_permissions": {"ignore"},
	}, func(string) error { return &NotFoundError{Kind: "file", Name: path} }, &out)
	if err != nil {
		return FileMetadata{}, err
	}
	return FileMetadata{Type: out.Type, Checksum: out.Checksum.Value}, nil
}
