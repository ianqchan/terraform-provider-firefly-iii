package firefly

import (
	"context"
	"net/http"
)

// Category mirrors the Firefly API Category schema. Pointers are used
// for fields that are optional and nullable so we can distinguish "not
// sent" from "sent as null".
type Category struct {
	// CreatedAt / UpdatedAt are populated on read only.
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`

	Name  string  `json:"name"`
	Notes *string `json:"notes,omitempty"`
}

func (c *Client) CreateCategory(ctx context.Context, in Category) (Item[Category], error) {
	return doSingle[Category](ctx, c, http.MethodPost, "/v1/categories", in)
}

func (c *Client) GetCategory(ctx context.Context, id string) (Item[Category], error) {
	return doSingle[Category](ctx, c, http.MethodGet, "/v1/categories/"+id, nil)
}

func (c *Client) UpdateCategory(ctx context.Context, id string, in Category) (Item[Category], error) {
	return doSingle[Category](ctx, c, http.MethodPut, "/v1/categories/"+id, in)
}

func (c *Client) DeleteCategory(ctx context.Context, id string) error {
	return doDelete(ctx, c, "/v1/categories/"+id)
}

func (c *Client) ListCategories(ctx context.Context) ([]Item[Category], error) {
	return doList[Category](ctx, c, "/v1/categories", nil)
}
