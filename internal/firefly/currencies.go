package firefly

import (
	"context"
	"net/http"
)

// Currency mirrors the Firefly API currency schema. It's a read-only
// entity from the provider's point of view — Firefly currencies are
// installation-level configuration set up server-side, not something
// terraform should manage. Exposed via the fireflyiii_currency data
// source so consumers can resolve currency_id from a currency_code
// (e.g. "MYR") without hardcoding the numeric ID.
type Currency struct {
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`

	Code          string `json:"code"`
	Name          string `json:"name"`
	Symbol        string `json:"symbol"`
	DecimalPlaces int    `json:"decimal_places"`

	Enabled bool `json:"enabled"`
	Default bool `json:"default"`
	Primary bool `json:"primary"`
	Native  bool `json:"native"`
}

// GetCurrency fetches a currency by its ISO 4217 code (e.g. "USD",
// "MYR"). Firefly's endpoint accepts the code as the path parameter
// directly.
func (c *Client) GetCurrency(ctx context.Context, code string) (Item[Currency], error) {
	return doSingle[Currency](ctx, c, http.MethodGet, "/v1/currencies/"+code, nil)
}

// ListCurrencies returns every currency configured on the Firefly
// instance, enabled or not.
func (c *Client) ListCurrencies(ctx context.Context) ([]Item[Currency], error) {
	return doList[Currency](ctx, c, "/v1/currencies", nil)
}
