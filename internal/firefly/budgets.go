package firefly

import (
	"context"
	"net/http"
)

// Budget mirrors the Firefly API Budget schema.
type Budget struct {
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`

	Name         string  `json:"name"`
	Active       *bool   `json:"active,omitempty"`
	Order        *int    `json:"order,omitempty"`
	Notes        *string `json:"notes,omitempty"`
	FireWebhooks *bool   `json:"fire_webhooks,omitempty"`

	AutoBudgetType         *string `json:"auto_budget_type,omitempty"`
	AutoBudgetCurrencyID   *string `json:"auto_budget_currency_id,omitempty"`
	AutoBudgetCurrencyCode *string `json:"auto_budget_currency_code,omitempty"`
	AutoBudgetAmount       *string `json:"auto_budget_amount,omitempty"`
	AutoBudgetPeriod       *string `json:"auto_budget_period,omitempty"`
}

func (c *Client) CreateBudget(ctx context.Context, in Budget) (Item[Budget], error) {
	return doSingle[Budget](ctx, c, http.MethodPost, "/v1/budgets", in)
}

func (c *Client) GetBudget(ctx context.Context, id string) (Item[Budget], error) {
	return doSingle[Budget](ctx, c, http.MethodGet, "/v1/budgets/"+id, nil)
}

func (c *Client) UpdateBudget(ctx context.Context, id string, in Budget) (Item[Budget], error) {
	return doSingle[Budget](ctx, c, http.MethodPut, "/v1/budgets/"+id, in)
}

func (c *Client) DeleteBudget(ctx context.Context, id string) error {
	return doDelete(ctx, c, "/v1/budgets/"+id)
}

func (c *Client) ListBudgets(ctx context.Context) ([]Item[Budget], error) {
	return doList[Budget](ctx, c, "/v1/budgets", nil)
}

// BudgetLimit is a time-bounded spending limit on a Budget. Stored as
// a sub-resource: /v1/budgets/{budgetID}/limits.
type BudgetLimit struct {
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`

	BudgetID string `json:"budget_id,omitempty"` // read-only; set via path

	Start  string  `json:"start"`
	End    string  `json:"end"`
	Amount string  `json:"amount"`
	Notes  *string `json:"notes,omitempty"`

	// Period is set by Firefly when the limit was auto-generated; the
	// provider treats this as read-only.
	Period *string `json:"period,omitempty"`

	CurrencyID   *string `json:"currency_id,omitempty"`
	CurrencyCode *string `json:"currency_code,omitempty"`

	FireWebhooks *bool `json:"fire_webhooks,omitempty"`
}

func (c *Client) CreateBudgetLimit(ctx context.Context, budgetID string, in BudgetLimit) (Item[BudgetLimit], error) {
	return doSingle[BudgetLimit](ctx, c, http.MethodPost, "/v1/budgets/"+budgetID+"/limits", in)
}

// GetBudgetLimit reads a single limit. The Firefly API exposes this at
// /v1/budgets/{id}/limits/{limitId}; we accept both IDs to keep the
// path explicit.
func (c *Client) GetBudgetLimit(ctx context.Context, budgetID, limitID string) (Item[BudgetLimit], error) {
	return doSingle[BudgetLimit](ctx, c, http.MethodGet, "/v1/budgets/"+budgetID+"/limits/"+limitID, nil)
}

func (c *Client) UpdateBudgetLimit(ctx context.Context, budgetID, limitID string, in BudgetLimit) (Item[BudgetLimit], error) {
	return doSingle[BudgetLimit](ctx, c, http.MethodPut, "/v1/budgets/"+budgetID+"/limits/"+limitID, in)
}

func (c *Client) DeleteBudgetLimit(ctx context.Context, budgetID, limitID string) error {
	return doDelete(ctx, c, "/v1/budgets/"+budgetID+"/limits/"+limitID)
}

func (c *Client) ListBudgetLimits(ctx context.Context, budgetID string) ([]Item[BudgetLimit], error) {
	return doList[BudgetLimit](ctx, c, "/v1/budgets/"+budgetID+"/limits", nil)
}
