// Package firefly is a narrow HTTP client for the Firefly III v1 API.
//
// It is intentionally hand-written rather than generated. The Firefly III
// OpenAPI spec encodes IDs and money amounts as strings and wraps every
// response in a JSON:API envelope (`{"data": {"type", "id", "attributes"}}`),
// which fights generated-client ergonomics. The total API surface this
// provider exercises is ~30 endpoints, so we keep it small and explicit.
//
// All resource-specific methods (CreateCategory, ListAccounts, etc.) live
// in sibling files (accounts.go, categories.go, ...). This file holds the
// transport: constructor, request execution, JSON:API unwrapping, and
// error decoding.
package firefly

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// UserAgent identifies the provider in Firefly's logs. The Firefly demo
// site filters curl/wget user agents; setting our own here makes log
// triage easy if anything ever goes wrong against a real instance.
const UserAgent = "terraform-provider-firefly-iii"

// Client talks to a single Firefly III instance.
//
// The zero value is not usable; construct via NewClient.
type Client struct {
	baseURL      *url.URL // already includes the "/api" suffix
	token        string
	httpClient   *http.Client
	extraHeaders map[string]string
}

// Option configures a Client at construction time.
type Option func(*Client)

// WithHTTPClient overrides the default *http.Client. Useful in tests
// (httptest.Server) and for callers who want a custom transport.
func WithHTTPClient(c *http.Client) Option {
	return func(cl *Client) { cl.httpClient = c }
}

// WithInsecureSkipVerify disables TLS verification. Only intended for
// self-signed certificates on internal Firefly instances; the provider
// surfaces this as an opt-in attribute and prints a warning when set.
func WithInsecureSkipVerify() Option {
	return func(cl *Client) {
		tr, ok := cl.httpClient.Transport.(*http.Transport)
		if !ok {
			tr = http.DefaultTransport.(*http.Transport).Clone()
			cl.httpClient.Transport = tr
		}
		if tr.TLSClientConfig == nil {
			tr.TLSClientConfig = &tls.Config{}
		}
		tr.TLSClientConfig.InsecureSkipVerify = true
	}
}

// WithTimeout sets the per-request timeout on the underlying http.Client.
// Defaults to 30s if unset.
func WithTimeout(d time.Duration) Option {
	return func(cl *Client) { cl.httpClient.Timeout = d }
}

// WithExtraHeaders adds headers that are set on every request. Used to
// satisfy edge auth (X-API-Key at an Envoy Gateway, Cloudflare Access
// service tokens, etc.) that layers on top of Firefly's own PAT. Keys
// with special meaning to the client (Authorization, Accept,
// Content-Type, User-Agent, X-Trace-Id) are silently ignored to avoid
// breaking Firefly's own contract; a warning is not raised here because
// the client has no diagnostic sink at this layer.
func WithExtraHeaders(h map[string]string) Option {
	return func(cl *Client) {
		if len(h) == 0 {
			return
		}
		reserved := map[string]struct{}{
			"authorization": {}, "accept": {}, "content-type": {},
			"user-agent": {}, "x-trace-id": {},
		}
		out := make(map[string]string, len(h))
		for k, v := range h {
			if _, bad := reserved[strings.ToLower(k)]; bad {
				continue
			}
			out[k] = v
		}
		cl.extraHeaders = out
	}
}

// NewClient constructs a Client.
//
// baseURL should be the *root* of the Firefly instance (e.g.
// "https://finance.example.com"); the "/api" suffix is appended
// automatically. token is a Personal Access Token created from
// Profile -> OAuth -> Personal access tokens in the Firefly UI.
func NewClient(baseURL, token string, opts ...Option) (*Client, error) {
	if baseURL == "" {
		return nil, fmt.Errorf("firefly: baseURL is required")
	}
	if token == "" {
		return nil, fmt.Errorf("firefly: token is required")
	}
	u, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil {
		return nil, fmt.Errorf("firefly: invalid baseURL %q: %w", baseURL, err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("firefly: baseURL %q must include scheme and host", baseURL)
	}
	// Append /api once; if the user already included it, leave it alone.
	if !strings.HasSuffix(u.Path, "/api") {
		u.Path = strings.TrimRight(u.Path, "/") + "/api"
	}
	c := &Client{
		baseURL: u,
		token:   token,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
	for _, o := range opts {
		o(c)
	}
	return c, nil
}

// BaseURL returns the configured Firefly root (without /api), useful
// for diagnostics.
func (c *Client) BaseURL() string {
	u := *c.baseURL
	u.Path = strings.TrimSuffix(u.Path, "/api")
	return u.String()
}

// jsonAPIEnvelope wraps a single resource response.
type jsonAPIEnvelope[T any] struct {
	Data struct {
		Type       string `json:"type"`
		ID         string `json:"id"`
		Attributes T      `json:"attributes"`
	} `json:"data"`
}

// jsonAPIList wraps a collection response.
type jsonAPIList[T any] struct {
	Data []struct {
		Type       string `json:"type"`
		ID         string `json:"id"`
		Attributes T      `json:"attributes"`
	} `json:"data"`
	Meta struct {
		Pagination struct {
			Total       int `json:"total"`
			Count       int `json:"count"`
			PerPage     int `json:"per_page"`
			CurrentPage int `json:"current_page"`
			TotalPages  int `json:"total_pages"`
		} `json:"pagination"`
	} `json:"meta"`
}

// Item is the unwrapped form returned to callers: just an ID + the
// attributes block. The provider doesn't care about JSON:API "type".
type Item[T any] struct {
	ID         string
	Attributes T
}

// doSingle executes a request and decodes a single-object response.
// If out is nil, the response body is read and discarded (useful for
// DELETE).
func doSingle[T any](ctx context.Context, c *Client, method, path string, body any) (Item[T], error) {
	var zero Item[T]
	resp, err := c.do(ctx, method, path, body)
	if err != nil {
		return zero, err
	}
	defer resp.Body.Close()
	if err := checkStatus(resp); err != nil {
		return zero, err
	}
	if resp.StatusCode == http.StatusNoContent || resp.ContentLength == 0 {
		return zero, nil
	}
	var env jsonAPIEnvelope[T]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return zero, fmt.Errorf("firefly: decode %s %s: %w", method, path, err)
	}
	return Item[T]{ID: env.Data.ID, Attributes: env.Data.Attributes}, nil
}

// doList executes a GET and walks pagination, returning every item.
// Capped at 10,000 items to avoid runaway loops.
func doList[T any](ctx context.Context, c *Client, path string, query url.Values) ([]Item[T], error) {
	const hardCap = 10_000
	if query == nil {
		query = url.Values{}
	}
	if query.Get("limit") == "" {
		query.Set("limit", "100")
	}
	var out []Item[T]
	page := 1
	for {
		query.Set("page", fmt.Sprintf("%d", page))
		fullPath := path + "?" + query.Encode()
		resp, err := c.do(ctx, http.MethodGet, fullPath, nil)
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp); err != nil {
			resp.Body.Close()
			return nil, err
		}
		var env jsonAPIList[T]
		if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("firefly: decode list %s: %w", path, err)
		}
		resp.Body.Close()
		for _, d := range env.Data {
			out = append(out, Item[T]{ID: d.ID, Attributes: d.Attributes})
			if len(out) >= hardCap {
				return out, fmt.Errorf("firefly: list %s exceeded %d items", path, hardCap)
			}
		}
		if env.Meta.Pagination.CurrentPage >= env.Meta.Pagination.TotalPages || env.Meta.Pagination.TotalPages == 0 {
			return out, nil
		}
		page++
	}
}

// doDelete is a convenience for DELETE requests where we expect 204
// and don't decode a body.
func doDelete(ctx context.Context, c *Client, path string) error {
	resp, err := c.do(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return checkStatus(resp)
}

// do builds and executes a single HTTP request. Caller is responsible
// for reading & closing resp.Body.
func (c *Client) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reqBody io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("firefly: marshal %s %s body: %w", method, path, err)
		}
		reqBody = bytes.NewReader(buf)
	}

	// path may already include a query string; we treat it as the
	// trailing portion appended to baseURL.
	u := *c.baseURL
	if strings.HasPrefix(path, "/") {
		u.Path += path
	} else {
		u.Path += "/" + path
	}
	// If the caller embedded a "?query" in path, ResolveReference loses
	// it; the simpler approach is to split it out here.
	if idx := strings.Index(path, "?"); idx >= 0 {
		u.Path = c.baseURL.Path + path[:idx]
		u.RawQuery = path[idx+1:]
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), reqBody)
	if err != nil {
		return nil, fmt.Errorf("firefly: build %s %s: %w", method, path, err)
	}
	req.Header.Set("Accept", "application/vnd.api+json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("X-Trace-Id", newTraceID())
	for k, v := range c.extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("firefly: %s %s: %w", method, path, err)
	}
	return resp, nil
}

// newTraceID returns a UUIDv4 string used as the X-Trace-Id header.
//
// Firefly III validates this header strictly (as of 6.6.3 the API
// middleware rejects anything that isn't a canonical
// 8-4-4-4-12 hex UUID with a 400 "Bad X-Trace-Id header"), so a
// plain 32-hex string is not accepted. RFC 4122 §4.4 variant/version
// bits are set so the value parses as a v4 UUID for downstream tools.
func newTraceID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant RFC 4122
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]),
	)
}
