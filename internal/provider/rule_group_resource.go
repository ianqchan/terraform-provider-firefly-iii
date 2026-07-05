package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/firefly"
	"github.com/ian-cq/terraform-provider-firefly-iii/internal/provider/fireflytypes"
)

var _ resource.Resource = &ruleGroupResource{}
var _ resource.ResourceWithConfigure = &ruleGroupResource{}
var _ resource.ResourceWithImportState = &ruleGroupResource{}

func NewRuleGroupResource() resource.Resource { return &ruleGroupResource{} }

type ruleGroupResource struct{ client *firefly.Client }

type ruleGroupModel struct {
	ID          types.String                    `tfsdk:"id"`
	Title       types.String                    `tfsdk:"title"`
	Description fireflytypes.TrimmedStringValue `tfsdk:"description"`
	Order       types.Int64                     `tfsdk:"order"`
	Active      types.Bool                      `tfsdk:"active"`
	CreatedAt   types.String                    `tfsdk:"created_at"`
	UpdatedAt   types.String                    `tfsdk:"updated_at"`
}

func (r *ruleGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_rule_group"
}

func (r *ruleGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A Firefly III rule group. Deleting a group cascades to its rules.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"title":       schema.StringAttribute{Required: true, Description: "Rule group title. Must be unique within a user."},
			"description": schema.StringAttribute{Optional: true, CustomType: fireflytypes.TrimmedStringType{}, Description: "Free-form description. Trailing whitespace absorbed by the custom string type."},
			"order":       schema.Int64Attribute{Optional: true, Computed: true},
			"active":      schema.BoolAttribute{Optional: true, Computed: true, Description: "Defaults to true."},
			"created_at":  schema.StringAttribute{Computed: true},
			"updated_at":  schema.StringAttribute{Computed: true},
		},
	}
}

func (r *ruleGroupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c, ok := clientFromResourceData(req, resp); ok {
		r.client = c
	}
}

func (r *ruleGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ruleGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.CreateRuleGroup(ctx, ruleGroupToAPI(plan))
	if err != nil {
		resp.Diagnostics.AddError("Create rule_group failed", err.Error())
		return
	}
	ruleGroupToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ruleGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ruleGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.GetRuleGroup(ctx, state.ID.ValueString())
	if err != nil {
		if firefly.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Read rule_group failed", err.Error())
		return
	}
	ruleGroupToState(out, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *ruleGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ruleGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.UpdateRuleGroup(ctx, plan.ID.ValueString(), ruleGroupToAPI(plan))
	if err != nil {
		resp.Diagnostics.AddError("Update rule_group failed", err.Error())
		return
	}
	ruleGroupToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ruleGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ruleGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteRuleGroup(ctx, state.ID.ValueString()); err != nil && !firefly.IsNotFound(err) {
		resp.Diagnostics.AddError("Delete rule_group failed", err.Error())
	}
}

func (r *ruleGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func ruleGroupToAPI(m ruleGroupModel) firefly.RuleGroup {
	return firefly.RuleGroup{
		Title:       m.Title.ValueString(),
		Description: m.Description.AsPointer(),
		Order:       intFromTF(m.Order),
		Active:      boolFromTF(m.Active),
	}
}

func ruleGroupToState(out firefly.Item[firefly.RuleGroup], m *ruleGroupModel) {
	m.ID = types.StringValue(out.ID)
	m.Title = types.StringValue(out.Attributes.Title)
	m.Description = fireflytypes.NewTrimmedStringPointerValue(out.Attributes.Description)
	m.Order = intToTF(out.Attributes.Order)
	m.Active = boolToTF(out.Attributes.Active)
	m.CreatedAt = strToTFNonEmpty(out.Attributes.CreatedAt)
	m.UpdatedAt = strToTFNonEmpty(out.Attributes.UpdatedAt)
}
