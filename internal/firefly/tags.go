package firefly

import (
	"context"
	"net/http"
)

// Tag mirrors the Firefly API Tag schema. The path identifier accepts
// either the tag string or the numeric ID; this client always uses the
// numeric ID so renames don't break terraform state.
type Tag struct {
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`

	Tag         string   `json:"tag"`
	Date        *string  `json:"date,omitempty"`
	Description *string  `json:"description,omitempty"`
	Latitude    *float64 `json:"latitude,omitempty"`
	Longitude   *float64 `json:"longitude,omitempty"`
	ZoomLevel   *int     `json:"zoom_level,omitempty"`
}

func (c *Client) CreateTag(ctx context.Context, in Tag) (Item[Tag], error) {
	return doSingle[Tag](ctx, c, http.MethodPost, "/v1/tags", in)
}

func (c *Client) GetTag(ctx context.Context, id string) (Item[Tag], error) {
	return doSingle[Tag](ctx, c, http.MethodGet, "/v1/tags/"+id, nil)
}

func (c *Client) UpdateTag(ctx context.Context, id string, in Tag) (Item[Tag], error) {
	return doSingle[Tag](ctx, c, http.MethodPut, "/v1/tags/"+id, in)
}

func (c *Client) DeleteTag(ctx context.Context, id string) error {
	return doDelete(ctx, c, "/v1/tags/"+id)
}

func (c *Client) ListTags(ctx context.Context) ([]Item[Tag], error) {
	return doList[Tag](ctx, c, "/v1/tags", nil)
}
