package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
)

var _ datasource.DataSource = &budgetDataSource{}
var _ datasource.DataSourceWithConfigure = &budgetDataSource{}

func NewBudgetDataSource() datasource.DataSource { return &budgetDataSource{} }

type budgetDataSource struct{ client *firefly.Client }

func (d *budgetDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_budget"
}

func (d *budgetDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Look up an existing Firefly III budget by ID or by name.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Optional: true, Computed: true},
			"name": schema.StringAttribute{Optional: true, Computed: true},
			"active":                    schema.BoolAttribute{Computed: true},
			"order":                     schema.Int64Attribute{Computed: true},
			"notes":                     schema.StringAttribute{Computed: true},
			"fire_webhooks":             schema.BoolAttribute{Computed: true},
			"auto_budget_type":          schema.StringAttribute{Computed: true},
			"auto_budget_currency_code": schema.StringAttribute{Computed: true},
			"auto_budget_currency_id":   schema.StringAttribute{Computed: true},
			"auto_budget_amount":        schema.StringAttribute{Computed: true},
			"auto_budget_period":        schema.StringAttribute{Computed: true},
			"created_at":                schema.StringAttribute{Computed: true},
			"updated_at":                schema.StringAttribute{Computed: true},
		},
	}
}

func (d *budgetDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c, ok := clientFromDataSourceData(req, resp); ok {
		d.client = c
	}
}

func (d *budgetDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg budgetModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	hasID := !cfg.ID.IsNull() && cfg.ID.ValueString() != ""
	hasName := !cfg.Name.IsNull() && cfg.Name.ValueString() != ""
	if hasID == hasName {
		resp.Diagnostics.AddError("Ambiguous lookup", "Exactly one of `id` or `name` must be set.")
		return
	}
	var out firefly.Item[firefly.Budget]
	if hasID {
		got, err := d.client.GetBudget(ctx, cfg.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Read budget failed", err.Error())
			return
		}
		out = got
	} else {
		list, err := d.client.ListBudgets(ctx)
		if err != nil {
			resp.Diagnostics.AddError("List budgets failed", err.Error())
			return
		}
		target := cfg.Name.ValueString()
		var found *firefly.Item[firefly.Budget]
		for i := range list {
			if list[i].Attributes.Name == target {
				found = &list[i]
				break
			}
		}
		if found == nil {
			resp.Diagnostics.AddError("Budget not found", fmt.Sprintf("No Firefly budget named %q.", target))
			return
		}
		out = *found
	}
	budgetToState(out, &cfg)
	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}
