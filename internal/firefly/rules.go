package firefly

import (
	"context"
	"net/http"
)

// RuleGroup mirrors the Firefly API RuleGroup schema.
type RuleGroup struct {
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`

	Title       string  `json:"title"`
	Description *string `json:"description,omitempty"`
	Order       *int    `json:"order,omitempty"`
	Active      *bool   `json:"active,omitempty"`
}

func (c *Client) CreateRuleGroup(ctx context.Context, in RuleGroup) (Item[RuleGroup], error) {
	return doSingle[RuleGroup](ctx, c, http.MethodPost, "/v1/rule-groups", in)
}

func (c *Client) GetRuleGroup(ctx context.Context, id string) (Item[RuleGroup], error) {
	return doSingle[RuleGroup](ctx, c, http.MethodGet, "/v1/rule-groups/"+id, nil)
}

func (c *Client) UpdateRuleGroup(ctx context.Context, id string, in RuleGroup) (Item[RuleGroup], error) {
	return doSingle[RuleGroup](ctx, c, http.MethodPut, "/v1/rule-groups/"+id, in)
}

func (c *Client) DeleteRuleGroup(ctx context.Context, id string) error {
	return doDelete(ctx, c, "/v1/rule-groups/"+id)
}

func (c *Client) ListRuleGroups(ctx context.Context) ([]Item[RuleGroup], error) {
	return doList[RuleGroup](ctx, c, "/v1/rule-groups", nil)
}

// Rule mirrors the Firefly API Rule schema. Triggers and Actions are
// nested lists; the API replaces the full list on every PUT, so the
// provider always sends the complete desired state.
type Rule struct {
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`

	Title          string  `json:"title"`
	Description    *string `json:"description,omitempty"`
	RuleGroupID    string  `json:"rule_group_id,omitempty"`
	RuleGroupTitle *string `json:"rule_group_title,omitempty"` // alternative to ID on create
	Order          *int    `json:"order,omitempty"`
	Trigger        string  `json:"trigger,omitempty"`
	Active         *bool   `json:"active,omitempty"`
	Strict         *bool   `json:"strict,omitempty"`
	StopProcessing *bool   `json:"stop_processing,omitempty"`

	Triggers []RuleTrigger `json:"triggers"`
	Actions  []RuleAction  `json:"actions"`
}

type RuleTrigger struct {
	Type           string `json:"type"`
	Value          string `json:"value"`
	Order          *int   `json:"order,omitempty"`
	Active         *bool  `json:"active,omitempty"`
	Prohibited     *bool  `json:"prohibited,omitempty"`
	StopProcessing *bool  `json:"stop_processing,omitempty"`
}

type RuleAction struct {
	Type           string  `json:"type"`
	Value          *string `json:"value,omitempty"`
	Order          *int    `json:"order,omitempty"`
	Active         *bool   `json:"active,omitempty"`
	StopProcessing *bool   `json:"stop_processing,omitempty"`
}

func (c *Client) CreateRule(ctx context.Context, in Rule) (Item[Rule], error) {
	return doSingle[Rule](ctx, c, http.MethodPost, "/v1/rules", in)
}

func (c *Client) GetRule(ctx context.Context, id string) (Item[Rule], error) {
	return doSingle[Rule](ctx, c, http.MethodGet, "/v1/rules/"+id, nil)
}

func (c *Client) UpdateRule(ctx context.Context, id string, in Rule) (Item[Rule], error) {
	return doSingle[Rule](ctx, c, http.MethodPut, "/v1/rules/"+id, in)
}

func (c *Client) DeleteRule(ctx context.Context, id string) error {
	return doDelete(ctx, c, "/v1/rules/"+id)
}

func (c *Client) ListRules(ctx context.Context) ([]Item[Rule], error) {
	return doList[Rule](ctx, c, "/v1/rules", nil)
}
