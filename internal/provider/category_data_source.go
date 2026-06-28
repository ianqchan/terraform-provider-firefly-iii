package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
)

var _ datasource.DataSource = &categoryDataSource{}
var _ datasource.DataSourceWithConfigure = &categoryDataSource{}

func NewCategoryDataSource() datasource.DataSource { return &categoryDataSource{} }

type categoryDataSource struct {
	client *firefly.Client
}

// Either id OR name must be set. The other becomes Computed.
type categoryDataModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	Notes     types.String `tfsdk:"notes"`
	CreatedAt types.String `tfsdk:"created_at"`
	UpdatedAt types.String `tfsdk:"updated_at"`
}

func (d *categoryDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_category"
}

func (d *categoryDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Look up an existing Firefly III category by ID or by name.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Description: "Firefly category ID. One of `id` or `name` must be set.", Optional: true, Computed: true},
			"name": schema.StringAttribute{Description: "Category name. One of `id` or `name` must be set.", Optional: true, Computed: true},
			"notes":      schema.StringAttribute{Computed: true},
			"created_at": schema.StringAttribute{Computed: true},
			"updated_at": schema.StringAttribute{Computed: true},
		},
	}
}

func (d *categoryDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c, ok := clientFromDataSourceData(req, resp); ok {
		d.client = c
	}
}

func (d *categoryDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg categoryDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	hasID := !cfg.ID.IsNull() && cfg.ID.ValueString() != ""
	hasName := !cfg.Name.IsNull() && cfg.Name.ValueString() != ""
	if hasID == hasName {
		resp.Diagnostics.AddError("Ambiguous lookup", "Exactly one of `id` or `name` must be set on data.fireflyiii_category.")
		return
	}

	var out firefly.Item[firefly.Category]
	if hasID {
		got, err := d.client.GetCategory(ctx, cfg.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Read category failed", err.Error())
			return
		}
		out = got
	} else {
		list, err := d.client.ListCategories(ctx)
		if err != nil {
			resp.Diagnostics.AddError("List categories failed", err.Error())
			return
		}
		target := cfg.Name.ValueString()
		var found *firefly.Item[firefly.Category]
		for i := range list {
			if list[i].Attributes.Name == target {
				found = &list[i]
				break
			}
		}
		if found == nil {
			resp.Diagnostics.AddError("Category not found", fmt.Sprintf("No Firefly category named %q.", target))
			return
		}
		out = *found
	}

	cfg.ID = types.StringValue(out.ID)
	cfg.Name = types.StringValue(out.Attributes.Name)
	cfg.Notes = strToTF(out.Attributes.Notes)
	cfg.CreatedAt = strToTFNonEmpty(out.Attributes.CreatedAt)
	cfg.UpdatedAt = strToTFNonEmpty(out.Attributes.UpdatedAt)

	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}
