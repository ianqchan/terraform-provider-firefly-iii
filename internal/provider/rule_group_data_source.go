package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
)

var _ datasource.DataSource = &ruleGroupDataSource{}
var _ datasource.DataSourceWithConfigure = &ruleGroupDataSource{}

func NewRuleGroupDataSource() datasource.DataSource { return &ruleGroupDataSource{} }

type ruleGroupDataSource struct{ client *firefly.Client }

func (d *ruleGroupDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_rule_group"
}

func (d *ruleGroupDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Look up an existing Firefly III rule group by ID or title.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Optional: true, Computed: true},
			"title":       schema.StringAttribute{Optional: true, Computed: true},
			"description": schema.StringAttribute{Computed: true},
			"order":       schema.Int64Attribute{Computed: true},
			"active":      schema.BoolAttribute{Computed: true},
			"created_at":  schema.StringAttribute{Computed: true},
			"updated_at":  schema.StringAttribute{Computed: true},
		},
	}
}

func (d *ruleGroupDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c, ok := clientFromDataSourceData(req, resp); ok {
		d.client = c
	}
}

func (d *ruleGroupDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg ruleGroupModel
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
	var out firefly.Item[firefly.RuleGroup]
	if hasID {
		got, err := d.client.GetRuleGroup(ctx, cfg.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Read rule_group failed", err.Error())
			return
		}
		out = got
	} else {
		list, err := d.client.ListRuleGroups(ctx)
		if err != nil {
			resp.Diagnostics.AddError("List rule_groups failed", err.Error())
			return
		}
		target := cfg.Title.ValueString()
		var found *firefly.Item[firefly.RuleGroup]
		for i := range list {
			if list[i].Attributes.Title == target {
				found = &list[i]
				break
			}
		}
		if found == nil {
			resp.Diagnostics.AddError("Rule group not found", fmt.Sprintf("No rule group titled %q.", target))
			return
		}
		out = *found
	}
	ruleGroupToState(out, &cfg)
	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}
