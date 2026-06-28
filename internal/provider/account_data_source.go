package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
)

var _ datasource.DataSource = &accountDataSource{}
var _ datasource.DataSourceWithConfigure = &accountDataSource{}

func NewAccountDataSource() datasource.DataSource { return &accountDataSource{} }

type accountDataSource struct{ client *firefly.Client }

func (d *accountDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_account"
}

func (d *accountDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Look up an existing Firefly III account by ID, or by (name, type).",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Optional: true, Computed: true, Description: "Numeric account ID. Exactly one of `id` or `name` must be set."},
			"name": schema.StringAttribute{Optional: true, Computed: true, Description: "Account name. Combine with `type` for uniqueness."},
			"type": schema.StringAttribute{Optional: true, Computed: true, Description: "Account type filter; required when looking up by name."},

			"active":            schema.BoolAttribute{Computed: true},
			"order":             schema.Int64Attribute{Computed: true},
			"include_net_worth": schema.BoolAttribute{Computed: true},

			"iban":           schema.StringAttribute{Computed: true},
			"bic":            schema.StringAttribute{Computed: true},
			"account_number": schema.StringAttribute{Computed: true},

			"opening_balance":      schema.StringAttribute{Computed: true},
			"opening_balance_date": schema.StringAttribute{Computed: true},
			"virtual_balance":      schema.StringAttribute{Computed: true},

			"currency_code": schema.StringAttribute{Computed: true},
			"currency_id":   schema.StringAttribute{Computed: true},

			"account_role":         schema.StringAttribute{Computed: true},
			"credit_card_type":     schema.StringAttribute{Computed: true},
			"monthly_payment_date": schema.StringAttribute{Computed: true},

			"liability_type":      schema.StringAttribute{Computed: true},
			"liability_direction": schema.StringAttribute{Computed: true},
			"interest":            schema.StringAttribute{Computed: true},
			"interest_period":     schema.StringAttribute{Computed: true},

			"notes":      schema.StringAttribute{Computed: true},
			"latitude":   schema.Float64Attribute{Computed: true},
			"longitude":  schema.Float64Attribute{Computed: true},
			"zoom_level": schema.Int64Attribute{Computed: true},

			"safe_delete":     schema.BoolAttribute{Computed: true},
			"current_balance": schema.StringAttribute{Computed: true},
			"created_at":      schema.StringAttribute{Computed: true},
			"updated_at":      schema.StringAttribute{Computed: true},
		},
	}
}

func (d *accountDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if c, ok := clientFromDataSourceData(req, resp); ok {
		d.client = c
	}
}

func (d *accountDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg accountModel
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
	var out firefly.Item[firefly.Account]
	if hasID {
		got, err := d.client.GetAccount(ctx, cfg.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Read account failed", err.Error())
			return
		}
		out = got
	} else {
		typeFilter := ""
		if !cfg.Type.IsNull() && !cfg.Type.IsUnknown() {
			typeFilter = cfg.Type.ValueString()
		}
		list, err := d.client.ListAccounts(ctx, typeFilter)
		if err != nil {
			resp.Diagnostics.AddError("List accounts failed", err.Error())
			return
		}
		target := cfg.Name.ValueString()
		var found *firefly.Item[firefly.Account]
		for i := range list {
			if list[i].Attributes.Name == target {
				if typeFilter != "" && list[i].Attributes.Type != typeFilter {
					continue
				}
				found = &list[i]
				break
			}
		}
		if found == nil {
			resp.Diagnostics.AddError("Account not found",
				fmt.Sprintf("No Firefly account named %q (type filter: %q).", target, typeFilter))
			return
		}
		out = *found
	}
	accountToState(out, &cfg)
	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}
