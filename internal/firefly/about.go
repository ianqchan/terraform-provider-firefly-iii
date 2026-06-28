package firefly

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// About is the subset of /v1/about response fields the provider cares
// about. The endpoint returns more (PHP version, DB driver, etc.) but
// Configure() only needs the version string for the precheck.
type About struct {
	Version    string `json:"version"`
	APIVersion string `json:"api_version"`
	PHPVersion string `json:"php_version"`
	OS         string `json:"os"`
	Driver     string `json:"driver"`
}

// Health hits /api/v1/about to confirm the base URL is reachable and
// the token is valid. Provider Configure() calls this so we fail fast
// with a useful error before any resource operations run.
//
// /v1/about does not use the JSON:API envelope used by the rest of the
// API; its body is {"data": {...about fields...}} with no "attributes"
// wrapper. We decode it directly here rather than complicating the
// generic doSingle helper.
//
// If the response body isn't JSON (e.g. the request was intercepted by
// an auth proxy that returned a login page) we surface a dedicated
// error so the user can tell "auth proxy in front of /api" apart from
// "Firefly server is broken".
func (c *Client) Health(ctx context.Context) (About, error) {
	resp, err := c.do(ctx, http.MethodGet, "/v1/about", nil)
	if err != nil {
		return About{}, err
	}
	defer resp.Body.Close()
	if err := checkStatus(resp); err != nil {
		return About{}, err
	}
	ct := resp.Header.Get("Content-Type")
	body, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return About{}, fmt.Errorf("firefly: read /v1/about: %w", readErr)
	}
	if !strings.Contains(ct, "json") {
		return About{}, fmt.Errorf("firefly: /v1/about returned non-JSON (content-type=%q). The Firefly API is likely behind an auth proxy that is intercepting /api requests; configure the proxy to allow Bearer-token requests through to /api/*. Body prefix: %q",
			ct, truncate(string(body), 200))
	}
	var env struct {
		Data About `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return About{}, fmt.Errorf("firefly: decode /v1/about: %w (body prefix: %q)", err, truncate(string(body), 200))
	}
	return env.Data, nil
}
