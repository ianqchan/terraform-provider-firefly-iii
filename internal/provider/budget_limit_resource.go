package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
	"github.com/ian-cq/terraform-provider-firefly-iii/internal/provider/fireflytypes"
)

var _ resource.Resource = &budgetLimitResource{}
var _ resource.ResourceWithConfigure = &budgetLimitResource{}
var _ resource.ResourceWithImportState = &budgetLimitResource{}

func NewBudgetLimitResource() resource.Resource { return &budgetLimitResource{} }

type budgetLimitResource struct{ client *firefly.Client }

type budgetLimitModel struct {
	ID           types.String                     `tfsdk:"id"`
	BudgetID     types.String                     `tfsdk:"budget_id"`
	Start        fireflytypes.DateOnlyStringValue `tfsdk:"start"`
	End          fireflytypes.DateOnlyStringValue `tfsdk:"end"`
	Amount       types.String                     `tfsdk:"amount"`
	CurrencyCode types.String                     `tfsdk:"currency_code"`
	CurrencyID   types.String                     `tfsdk:"currency_id"`
	Notes        fireflytypes.TrimmedStringValue  `tfsdk:"notes"`
	Period       types.String                     `tfsdk:"period"`
	FireWebhooks types.Bool                       `tfsdk:"fire_webhooks"`
	CreatedAt    types.String                     `tfsdk:"created_at"`
	UpdatedAt    types.String                     `tfsdk:"updated_at"`
}

func (r *budgetLimitResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_budget_limit"
}

func (r *budgetLimitResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A time-bounded spending limit attached to a Firefly III budget. Multiple limits per budget are allowed.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Description:   "Composite ID: `<budget_id>/<limit_id>` for import; just the numeric limit ID on read.",
			},
			"budget_id": schema.StringAttribute{
				Required:      true,
				Description:   "ID of the parent budget.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"start":         schema.StringAttribute{Required: true, CustomType: fireflytypes.DateOnlyStringType{}, Description: "Start date, YYYY-MM-DD. Firefly stores this as a timestamp; the custom string type absorbs the round-trip, so a timestamp in HCL is also accepted."},
			"end":           schema.StringAttribute{Required: true, CustomType: fireflytypes.DateOnlyStringType{}, Description: "End date, YYYY-MM-DD. Firefly stores this as a timestamp; the custom string type absorbs the round-trip, so a timestamp in HCL is also accepted."},
			"amount":        schema.StringAttribute{Required: true, Description: "Limit amount as a string (e.g. \"500.00\")."},
			"currency_code": schema.StringAttribute{Optional: true, Description: "Currency code; defaults to the user's primary currency."},
			"currency_id":   schema.StringAttribute{Computed: true},
			"notes":         schema.StringAttribute{Optional: true, CustomType: fireflytypes.TrimmedStringType{}, Description: "Free-form notes. Firefly strips trailing whitespace on write; the custom string type absorbs the round-trip."},
			"period":        schema.StringAttribute{Computed: true, Description: "Auto-budget period that produced this limit, if any."},
			"fire_webhooks": schema.BoolAttribute{Optional: true},
			"created_at":    schema.StringAttribute{Computed: true},
			"updated_at":    schema.StringAttribute{Computed: true},
		},
	}
}

func (r *budgetLimitResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c, ok := clientFromResourceData(req, resp); ok {
		r.client = c
	}
}

func (r *budgetLimitResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan budgetLimitModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.CreateBudgetLimit(ctx, plan.BudgetID.ValueString(), budgetLimitToAPI(plan))
	if err != nil {
		resp.Diagnostics.AddError("Create budget limit failed", err.Error())
		return
	}
	budgetLimitToState(out, plan.BudgetID.ValueString(), &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *budgetLimitResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state budgetLimitModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.GetBudgetLimit(ctx, state.BudgetID.ValueString(), state.ID.ValueString())
	if err != nil {
		if firefly.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Read budget limit failed", err.Error())
		return
	}
	budgetLimitToState(out, state.BudgetID.ValueString(), &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *budgetLimitResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan budgetLimitModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.UpdateBudgetLimit(ctx, plan.BudgetID.ValueString(), plan.ID.ValueString(), budgetLimitToAPI(plan))
	if err != nil {
		resp.Diagnostics.AddError("Update budget limit failed", err.Error())
		return
	}
	budgetLimitToState(out, plan.BudgetID.ValueString(), &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *budgetLimitResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state budgetLimitModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteBudgetLimit(ctx, state.BudgetID.ValueString(), state.ID.ValueString()); err != nil && !firefly.IsNotFound(err) {
		resp.Diagnostics.AddError("Delete budget limit failed", err.Error())
	}
}

// ImportState expects the composite ID "<budget_id>/<limit_id>" so we
// can populate both fields without an extra round trip.
func (r *budgetLimitResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			fmt.Sprintf("Expected `<budget_id>/<limit_id>`, got %q.", req.ID),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("budget_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func budgetLimitToAPI(m budgetLimitModel) firefly.BudgetLimit {
	return firefly.BudgetLimit{
		Start:        fireflytypes.DateOnly(m.Start.ValueString()),
		End:          fireflytypes.DateOnly(m.End.ValueString()),
		Amount:       m.Amount.ValueString(),
		CurrencyCode: strFromTF(m.CurrencyCode),
		Notes:        m.Notes.AsPointer(),
		FireWebhooks: boolFromTF(m.FireWebhooks),
	}
}

func budgetLimitToState(out firefly.Item[firefly.BudgetLimit], budgetID string, m *budgetLimitModel) {
	m.ID = types.StringValue(out.ID)
	m.BudgetID = types.StringValue(budgetID)
	m.Start = fireflytypes.NewDateOnlyStringValue(out.Attributes.Start)
	m.End = fireflytypes.NewDateOnlyStringValue(out.Attributes.End)
	m.Amount = types.StringValue(out.Attributes.Amount)
	m.CurrencyCode = strToTF(out.Attributes.CurrencyCode)
	m.CurrencyID = strToTF(out.Attributes.CurrencyID)
	m.Notes = fireflytypes.NewTrimmedStringPointerValue(out.Attributes.Notes)
	m.Period = strToTF(out.Attributes.Period)
	m.CreatedAt = strToTFNonEmpty(out.Attributes.CreatedAt)
	m.UpdatedAt = strToTFNonEmpty(out.Attributes.UpdatedAt)
}
