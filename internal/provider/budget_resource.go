package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
	"github.com/ian-cq/terraform-provider-firefly-iii/internal/provider/fireflytypes"
)

var _ resource.Resource = &budgetResource{}
var _ resource.ResourceWithConfigure = &budgetResource{}
var _ resource.ResourceWithImportState = &budgetResource{}

func NewBudgetResource() resource.Resource { return &budgetResource{} }

type budgetResource struct{ client *firefly.Client }

type budgetModel struct {
	ID           types.String                    `tfsdk:"id"`
	Name         types.String                    `tfsdk:"name"`
	Active       types.Bool                      `tfsdk:"active"`
	Order        types.Int64                     `tfsdk:"order"`
	Notes        fireflytypes.TrimmedStringValue `tfsdk:"notes"`
	FireWebhooks types.Bool                      `tfsdk:"fire_webhooks"`

	AutoBudgetType         types.String `tfsdk:"auto_budget_type"`
	AutoBudgetCurrencyCode types.String `tfsdk:"auto_budget_currency_code"`
	AutoBudgetCurrencyID   types.String `tfsdk:"auto_budget_currency_id"`
	AutoBudgetAmount       types.String `tfsdk:"auto_budget_amount"`
	AutoBudgetPeriod       types.String `tfsdk:"auto_budget_period"`

	CreatedAt types.String `tfsdk:"created_at"`
	UpdatedAt types.String `tfsdk:"updated_at"`
}

func (r *budgetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_budget"
}

func (r *budgetResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A Firefly III budget. Spending caps per time window live on `fireflyiii_budget_limit`.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"name": schema.StringAttribute{Required: true, Description: "Budget name."},
			"active": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Whether the budget is active. Defaults to true.",
			},
			"order": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Description: "Display order. Server may reassign.",
			},
			"notes":         schema.StringAttribute{Optional: true, CustomType: fireflytypes.TrimmedStringType{}, Description: "Free-form notes. Firefly strips trailing whitespace on write; the custom string type absorbs the round-trip."},
			"fire_webhooks": schema.BoolAttribute{Optional: true, Description: "Whether to fire webhooks on changes. Defaults true server-side."},

			"auto_budget_type": schema.StringAttribute{
				Optional:    true,
				Description: "Auto-budget type. One of: reset, rollover, none.",
				Validators:  []validator.String{stringvalidator.OneOf(firefly.ValidAutoBudgetTypes...)},
			},
			"auto_budget_currency_code": schema.StringAttribute{Optional: true, Description: "Currency code (ISO 4217) for the auto-budget amount."},
			"auto_budget_currency_id":   schema.StringAttribute{Computed: true, Description: "Numeric ID of the auto-budget currency; resolved by the server."},
			"auto_budget_amount":        schema.StringAttribute{Optional: true, Description: "Auto-budget amount, as a string (e.g. \"500.00\")."},
			"auto_budget_period": schema.StringAttribute{
				Optional:    true,
				Description: "Auto-budget period. One of: daily, weekly, monthly, quarterly, half-year, yearly.",
				Validators:  []validator.String{stringvalidator.OneOf(firefly.ValidAutoBudgetPeriods...)},
			},

			"created_at": schema.StringAttribute{Computed: true},
			"updated_at": schema.StringAttribute{Computed: true},
		},
	}
}

func (r *budgetResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c, ok := clientFromResourceData(req, resp); ok {
		r.client = c
	}
}

func (r *budgetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan budgetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.CreateBudget(ctx, budgetToAPI(plan))
	if err != nil {
		resp.Diagnostics.AddError("Create budget failed", err.Error())
		return
	}
	budgetToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *budgetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state budgetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.GetBudget(ctx, state.ID.ValueString())
	if err != nil {
		if firefly.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Read budget failed", err.Error())
		return
	}
	budgetToState(out, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *budgetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan budgetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.UpdateBudget(ctx, plan.ID.ValueString(), budgetToAPI(plan))
	if err != nil {
		resp.Diagnostics.AddError("Update budget failed", err.Error())
		return
	}
	budgetToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *budgetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state budgetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteBudget(ctx, state.ID.ValueString()); err != nil && !firefly.IsNotFound(err) {
		resp.Diagnostics.AddError("Delete budget failed", err.Error())
	}
}

func (r *budgetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func budgetToAPI(m budgetModel) firefly.Budget {
	return firefly.Budget{
		Name:                   m.Name.ValueString(),
		Active:                 boolFromTF(m.Active),
		Order:                  intFromTF(m.Order),
		Notes:                  m.Notes.AsPointer(),
		FireWebhooks:           boolFromTF(m.FireWebhooks),
		AutoBudgetType:         strFromTF(m.AutoBudgetType),
		AutoBudgetCurrencyCode: strFromTF(m.AutoBudgetCurrencyCode),
		AutoBudgetAmount:       strFromTF(m.AutoBudgetAmount),
		AutoBudgetPeriod:       strFromTF(m.AutoBudgetPeriod),
	}
}

func budgetToState(out firefly.Item[firefly.Budget], m *budgetModel) {
	m.ID = types.StringValue(out.ID)
	m.Name = types.StringValue(out.Attributes.Name)
	m.Active = boolToTF(out.Attributes.Active)
	m.Order = intToTF(out.Attributes.Order)
	m.Notes = fireflytypes.NewTrimmedStringPointerValue(out.Attributes.Notes)
	// fire_webhooks is a write-only behavioural flag; preserve whatever
	// the user wrote in HCL by not touching it on Read. The framework's
	// "value not modified" semantics keep it stable.
	m.AutoBudgetType = strToTF(out.Attributes.AutoBudgetType)
	m.AutoBudgetCurrencyCode = strToTF(out.Attributes.AutoBudgetCurrencyCode)
	m.AutoBudgetCurrencyID = strToTF(out.Attributes.AutoBudgetCurrencyID)
	m.AutoBudgetAmount = strToTF(out.Attributes.AutoBudgetAmount)
	m.AutoBudgetPeriod = strToTF(out.Attributes.AutoBudgetPeriod)
	m.CreatedAt = strToTFNonEmpty(out.Attributes.CreatedAt)
	m.UpdatedAt = strToTFNonEmpty(out.Attributes.UpdatedAt)
}
