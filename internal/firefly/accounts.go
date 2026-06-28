package firefly

import (
	"context"
	"net/http"
	"net/url"
)

// Account mirrors the Firefly API Account schema. Fields are marked
// omitempty so that *Update calls with zero values don't accidentally
// overwrite server-side defaults; the provider layer is responsible for
// populating every field the user has expressed in HCL.
type Account struct {
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`

	Name string `json:"name"`
	// Type is required on Create; on Update Firefly ignores it (account
	// type is immutable). The provider should not include it in update
	// bodies.
	Type string `json:"type,omitempty"`

	Active           *bool   `json:"active,omitempty"`
	Order            *int    `json:"order,omitempty"`
	IncludeNetWorth  *bool   `json:"include_net_worth,omitempty"`
	IBAN             *string `json:"iban,omitempty"`
	BIC              *string `json:"bic,omitempty"`
	AccountNumber    *string `json:"account_number,omitempty"`
	OpeningBalance   *string `json:"opening_balance,omitempty"`
	OpeningBalanceAt *string `json:"opening_balance_date,omitempty"`
	VirtualBalance   *string `json:"virtual_balance,omitempty"`

	// Use either CurrencyID or CurrencyCode. The provider's canonical
	// attribute is currency_code; CurrencyID is populated on read.
	CurrencyID   *string `json:"currency_id,omitempty"`
	CurrencyCode *string `json:"currency_code,omitempty"`

	// Asset-account specific.
	AccountRole        *string `json:"account_role,omitempty"`
	CreditCardType     *string `json:"credit_card_type,omitempty"`
	MonthlyPaymentDate *string `json:"monthly_payment_date,omitempty"`

	// Liability specific.
	LiabilityType      *string `json:"liability_type,omitempty"`
	LiabilityDirection *string `json:"liability_direction,omitempty"`
	Interest           *string `json:"interest,omitempty"`
	InterestPeriod     *string `json:"interest_period,omitempty"`

	Notes     *string  `json:"notes,omitempty"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
	ZoomLevel *int     `json:"zoom_level,omitempty"`

	// Populated on read only. Used by safe_delete to decide whether a
	// non-zero balance asset account can be torn down.
	CurrentBalance string `json:"current_balance,omitempty"`
}

func (c *Client) CreateAccount(ctx context.Context, in Account) (Item[Account], error) {
	return doSingle[Account](ctx, c, http.MethodPost, "/v1/accounts", in)
}

func (c *Client) GetAccount(ctx context.Context, id string) (Item[Account], error) {
	return doSingle[Account](ctx, c, http.MethodGet, "/v1/accounts/"+id, nil)
}

func (c *Client) UpdateAccount(ctx context.Context, id string, in Account) (Item[Account], error) {
	// Type is immutable per Firefly; strip it from the body to avoid
	// confusion in case the caller leaves it set.
	in.Type = ""
	return doSingle[Account](ctx, c, http.MethodPut, "/v1/accounts/"+id, in)
}

func (c *Client) DeleteAccount(ctx context.Context, id string) error {
	return doDelete(ctx, c, "/v1/accounts/"+id)
}

// ListAccounts optionally filters by type. typeFilter values match the
// AccountTypeFilter schema (e.g. "asset", "liability", "all").
func (c *Client) ListAccounts(ctx context.Context, typeFilter string) ([]Item[Account], error) {
	q := url.Values{}
	if typeFilter != "" {
		q.Set("type", typeFilter)
	}
	return doList[Account](ctx, c, "/v1/accounts", q)
}
