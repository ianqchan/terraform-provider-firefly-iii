package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
)

var _ datasource.DataSource = &ruleDataSource{}
var _ datasource.DataSourceWithConfigure = &ruleDataSource{}

func NewRuleDataSource() datasource.DataSource { return &ruleDataSource{} }

type ruleDataSource struct{ client *firefly.Client }

func (d *ruleDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_rule"
}

func (d *ruleDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Look up an existing Firefly III rule by ID or title.",
		Attributes: map[string]schema.Attribute{
			"id":               schema.StringAttribute{Optional: true, Computed: true},
			"title":            schema.StringAttribute{Optional: true, Computed: true},
			"description":      schema.StringAttribute{Computed: true},
			"rule_group_id":    schema.StringAttribute{Computed: true},
			"rule_group_title": schema.StringAttribute{Computed: true},
			"order":            schema.Int64Attribute{Computed: true},
			"trigger":          schema.StringAttribute{Computed: true},
			"active":           schema.BoolAttribute{Computed: true},
			"strict":           schema.BoolAttribute{Computed: true},
			"stop_processing":  schema.BoolAttribute{Computed: true},
			"created_at":       schema.StringAttribute{Computed: true},
			"updated_at":       schema.StringAttribute{Computed: true},

			"triggers": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type":            schema.StringAttribute{Computed: true},
						"value":           schema.StringAttribute{Computed: true},
						"order":           schema.Int64Attribute{Computed: true},
						"active":          schema.BoolAttribute{Computed: true},
						"prohibited":      schema.BoolAttribute{Computed: true},
						"stop_processing": schema.BoolAttribute{Computed: true},
					},
				},
			},
			"actions": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type":            schema.StringAttribute{Computed: true},
						"value":           schema.StringAttribute{Computed: true},
						"order":           schema.Int64Attribute{Computed: true},
						"active":          schema.BoolAttribute{Computed: true},
						"stop_processing": schema.BoolAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *ruleDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c, ok := clientFromDataSourceData(req, resp); ok {
		d.client = c
	}
}

func (d *ruleDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg ruleModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	hasID := !cfg.ID.IsNull() && cfg.ID.ValueString() != ""
	hasTitle := !cfg.Title.IsNull() && cfg.Title.ValueString() != ""
	if hasID == hasTitle {
		resp.Diagnostics.AddError("Ambiguous lookup", "Exactly one of `id` or `title` must be set.")
		return
	}
	var out firefly.Item[firefly.Rule]
	if hasID {
		got, err := d.client.GetRule(ctx, cfg.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Read rule failed", err.Error())
			return
		}
		out = got
	} else {
		list, err := d.client.ListRules(ctx)
		if err != nil {
			resp.Diagnostics.AddError("List rules failed", err.Error())
			return
		}
		target := cfg.Title.ValueString()
		var found *firefly.Item[firefly.Rule]
		for i := range list {
			if list[i].Attributes.Title == target {
				found = &list[i]
				break
			}
		}
		if found == nil {
			resp.Diagnostics.AddError("Rule not found", fmt.Sprintf("No rule titled %q.", target))
			return
		}
		out = *found
	}
	ruleToState(out, &cfg)
	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}
