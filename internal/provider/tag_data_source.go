package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
)

var _ datasource.DataSource = &tagDataSource{}
var _ datasource.DataSourceWithConfigure = &tagDataSource{}

func NewTagDataSource() datasource.DataSource { return &tagDataSource{} }

type tagDataSource struct{ client *firefly.Client }

func (d *tagDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tag"
}

func (d *tagDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Look up an existing Firefly III tag by ID or by label.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Description: "Tag numeric ID. One of `id` or `tag` must be set.", Optional: true, Computed: true},
			"tag":         schema.StringAttribute{Description: "Tag label. One of `id` or `tag` must be set.", Optional: true, Computed: true},
			"date":        schema.StringAttribute{Computed: true},
			"description": schema.StringAttribute{Computed: true},
			"latitude":    schema.Float64Attribute{Computed: true},
			"longitude":   schema.Float64Attribute{Computed: true},
			"zoom_level":  schema.Int64Attribute{Computed: true},
			"created_at":  schema.StringAttribute{Computed: true},
			"updated_at":  schema.StringAttribute{Computed: true},
		},
	}
}

func (d *tagDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c, ok := clientFromDataSourceData(req, resp); ok {
		d.client = c
	}
}

func (d *tagDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg tagModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	hasID := !cfg.ID.IsNull() && cfg.ID.ValueString() != ""
	hasTag := !cfg.Tag.IsNull() && cfg.Tag.ValueString() != ""
	if hasID == hasTag {
		resp.Diagnostics.AddError("Ambiguous lookup", "Exactly one of `id` or `tag` must be set.")
		return
	}
	var out firefly.Item[firefly.Tag]
	if hasID {
		got, err := d.client.GetTag(ctx, cfg.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Read tag failed", err.Error())
			return
		}
		out = got
	} else {
		list, err := d.client.ListTags(ctx)
		if err != nil {
			resp.Diagnostics.AddError("List tags failed", err.Error())
			return
		}
		target := cfg.Tag.ValueString()
		var found *firefly.Item[firefly.Tag]
		for i := range list {
			if list[i].Attributes.Tag == target {
				found = &list[i]
				break
			}
		}
		if found == nil {
			resp.Diagnostics.AddError("Tag not found", fmt.Sprintf("No Firefly tag labelled %q.", target))
			return
		}
		out = *found
	}
	tagToState(out, &cfg)
	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}
