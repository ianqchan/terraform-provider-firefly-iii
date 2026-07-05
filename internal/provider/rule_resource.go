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

var _ resource.Resource = &ruleResource{}
var _ resource.ResourceWithConfigure = &ruleResource{}
var _ resource.ResourceWithImportState = &ruleResource{}

func NewRuleResource() resource.Resource { return &ruleResource{} }

type ruleResource struct{ client *firefly.Client }

// ruleModel mirrors firefly.Rule. Triggers and actions are modelled as
// ordered Lists of nested objects so the user can express order via
// HCL position; on Read we preserve server-returned order.
type ruleModel struct {
	ID             types.String                    `tfsdk:"id"`
	Title          types.String                    `tfsdk:"title"`
	Description    fireflytypes.TrimmedStringValue `tfsdk:"description"`
	RuleGroupID    types.String                    `tfsdk:"rule_group_id"`
	RuleGroupTitle types.String                    `tfsdk:"rule_group_title"`
	Order          types.Int64                     `tfsdk:"order"`
	Trigger        types.String                    `tfsdk:"trigger"`
	Active         types.Bool                      `tfsdk:"active"`
	Strict         types.Bool                      `tfsdk:"strict"`
	StopProcessing types.Bool                      `tfsdk:"stop_processing"`

	Triggers []ruleTriggerModel `tfsdk:"triggers"`
	Actions  []ruleActionModel  `tfsdk:"actions"`

	CreatedAt types.String `tfsdk:"created_at"`
	UpdatedAt types.String `tfsdk:"updated_at"`
}

type ruleTriggerModel struct {
	Type           types.String `tfsdk:"type"`
	Value          types.String `tfsdk:"value"`
	Order          types.Int64  `tfsdk:"order"`
	Active         types.Bool   `tfsdk:"active"`
	Prohibited     types.Bool   `tfsdk:"prohibited"`
	StopProcessing types.Bool   `tfsdk:"stop_processing"`
}

type ruleActionModel struct {
	Type           types.String `tfsdk:"type"`
	Value          types.String `tfsdk:"value"`
	Order          types.Int64  `tfsdk:"order"`
	Active         types.Bool   `tfsdk:"active"`
	StopProcessing types.Bool   `tfsdk:"stop_processing"`
}

func (r *ruleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_rule"
}

func (r *ruleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A Firefly III transaction rule. Triggers and actions are PUT-replaced as a full list on every update.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"title":       schema.StringAttribute{Required: true},
			"description": schema.StringAttribute{Optional: true, CustomType: fireflytypes.TrimmedStringType{}, Description: "Free-form description. Trailing whitespace absorbed by the custom string type."},

			"rule_group_id":    schema.StringAttribute{Optional: true, Computed: true, Description: "Numeric ID of the parent rule group. Exactly one of rule_group_id or rule_group_title is required on create."},
			"rule_group_title": schema.StringAttribute{Optional: true, Description: "Title of the parent rule group; resolved server-side. Use rule_group_id once known."},

			"order": schema.Int64Attribute{Optional: true, Computed: true},
			"trigger": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "When the rule fires. One of: store-journal, update-journal, manual-activation.",
				Validators:  []validator.String{stringvalidator.OneOf(firefly.ValidRuleTriggerTypes...)},
			},
			"active":          schema.BoolAttribute{Optional: true, Computed: true, Description: "Defaults to true."},
			"strict":          schema.BoolAttribute{Optional: true, Computed: true, Description: "When true, every trigger must match (AND). When false, any trigger matching is enough (OR)."},
			"stop_processing": schema.BoolAttribute{Optional: true, Computed: true, Description: "Stop processing further rules in the group once this rule fires."},

			"created_at": schema.StringAttribute{Computed: true},
			"updated_at": schema.StringAttribute{Computed: true},
		},
		Blocks: map[string]schema.Block{
			"triggers": schema.ListNestedBlock{
				Description: "Ordered list of trigger conditions. List position is significant.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"type":            schema.StringAttribute{Required: true, Description: "Trigger keyword (e.g. description_contains, amount_more).", Validators: []validator.String{stringvalidator.OneOf(firefly.ValidRuleTriggerKeywords...)}},
						"value":           schema.StringAttribute{Required: true, Description: "Value to compare against."},
						"order":           schema.Int64Attribute{Optional: true, Computed: true},
						"active":          schema.BoolAttribute{Optional: true, Computed: true},
						"prohibited":      schema.BoolAttribute{Optional: true, Computed: true, Description: "Inverts the condition (NOT match)."},
						"stop_processing": schema.BoolAttribute{Optional: true, Computed: true},
					},
				},
			},
			"actions": schema.ListNestedBlock{
				Description: "Ordered list of actions to run when the rule fires.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"type":            schema.StringAttribute{Required: true, Description: "Action keyword (e.g. set_category, add_tag).", Validators: []validator.String{stringvalidator.OneOf(firefly.ValidRuleActionKeywords...)}},
						"value":           schema.StringAttribute{Optional: true, Description: "Value supplied to the action (e.g. tag name, category name). Omitted for actions like remove_all_tags or delete_transaction."},
						"order":           schema.Int64Attribute{Optional: true, Computed: true},
						"active":          schema.BoolAttribute{Optional: true, Computed: true},
						"stop_processing": schema.BoolAttribute{Optional: true, Computed: true},
					},
				},
			},
		},
	}
}

func (r *ruleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c, ok := clientFromResourceData(req, resp); ok {
		r.client = c
	}
}

func (r *ruleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ruleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.RuleGroupID.IsNull() && plan.RuleGroupTitle.IsNull() {
		resp.Diagnostics.AddError("Missing parent rule group", "Set rule_group_id or rule_group_title.")
		return
	}
	out, err := r.client.CreateRule(ctx, ruleToAPI(plan))
	if err != nil {
		resp.Diagnostics.AddError("Create rule failed", err.Error())
		return
	}
	ruleToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ruleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ruleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.GetRule(ctx, state.ID.ValueString())
	if err != nil {
		if firefly.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Read rule failed", err.Error())
		return
	}
	ruleToState(out, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *ruleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ruleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.UpdateRule(ctx, plan.ID.ValueString(), ruleToAPI(plan))
	if err != nil {
		resp.Diagnostics.AddError("Update rule failed", err.Error())
		return
	}
	ruleToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ruleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ruleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteRule(ctx, state.ID.ValueString()); err != nil && !firefly.IsNotFound(err) {
		resp.Diagnostics.AddError("Delete rule failed", err.Error())
	}
}

func (r *ruleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func ruleToAPI(m ruleModel) firefly.Rule {
	out := firefly.Rule{
		Title:          m.Title.ValueString(),
		Description:    m.Description.AsPointer(),
		Order:          intFromTF(m.Order),
		Active:         boolFromTF(m.Active),
		Strict:         boolFromTF(m.Strict),
		StopProcessing: boolFromTF(m.StopProcessing),
		Triggers:       make([]firefly.RuleTrigger, 0, len(m.Triggers)),
		Actions:        make([]firefly.RuleAction, 0, len(m.Actions)),
	}
	if !m.RuleGroupID.IsNull() && !m.RuleGroupID.IsUnknown() {
		out.RuleGroupID = m.RuleGroupID.ValueString()
	}
	if !m.RuleGroupTitle.IsNull() && !m.RuleGroupTitle.IsUnknown() {
		v := m.RuleGroupTitle.ValueString()
		if v != "" {
			out.RuleGroupTitle = &v
		}
	}
	if !m.Trigger.IsNull() && !m.Trigger.IsUnknown() {
		out.Trigger = m.Trigger.ValueString()
	}
	for _, t := range m.Triggers {
		out.Triggers = append(out.Triggers, firefly.RuleTrigger{
			Type:           t.Type.ValueString(),
			Value:          t.Value.ValueString(),
			Order:          intFromTF(t.Order),
			Active:         boolFromTF(t.Active),
			Prohibited:     boolFromTF(t.Prohibited),
			StopProcessing: boolFromTF(t.StopProcessing),
		})
	}
	for _, a := range m.Actions {
		out.Actions = append(out.Actions, firefly.RuleAction{
			Type:           a.Type.ValueString(),
			Value:          strFromTF(a.Value),
			Order:          intFromTF(a.Order),
			Active:         boolFromTF(a.Active),
			StopProcessing: boolFromTF(a.StopProcessing),
		})
	}
	return out
}

func ruleToState(out firefly.Item[firefly.Rule], m *ruleModel) {
	m.ID = types.StringValue(out.ID)
	m.Title = types.StringValue(out.Attributes.Title)
	m.Description = fireflytypes.NewTrimmedStringPointerValue(out.Attributes.Description)
	if out.Attributes.RuleGroupID != "" {
		m.RuleGroupID = types.StringValue(out.Attributes.RuleGroupID)
	}
	// rule_group_title is a write-only convenience; preserve plan value
	// (Read may not return it at all on some Firefly versions).
	if out.Attributes.RuleGroupTitle != nil {
		m.RuleGroupTitle = types.StringValue(*out.Attributes.RuleGroupTitle)
	}
	m.Order = intToTF(out.Attributes.Order)
	if out.Attributes.Trigger != "" {
		m.Trigger = types.StringValue(out.Attributes.Trigger)
	}
	m.Active = boolToTF(out.Attributes.Active)
	m.Strict = boolToTF(out.Attributes.Strict)
	m.StopProcessing = boolToTF(out.Attributes.StopProcessing)
	m.Triggers = make([]ruleTriggerModel, 0, len(out.Attributes.Triggers))
	for _, t := range out.Attributes.Triggers {
		m.Triggers = append(m.Triggers, ruleTriggerModel{
			Type:           types.StringValue(t.Type),
			Value:          types.StringValue(t.Value),
			Order:          intToTF(t.Order),
			Active:         boolToTF(t.Active),
			Prohibited:     boolToTF(t.Prohibited),
			StopProcessing: boolToTF(t.StopProcessing),
		})
	}
	m.Actions = make([]ruleActionModel, 0, len(out.Attributes.Actions))
	for _, a := range out.Attributes.Actions {
		m.Actions = append(m.Actions, ruleActionModel{
			Type:           types.StringValue(a.Type),
			Value:          strToTF(a.Value),
			Order:          intToTF(a.Order),
			Active:         boolToTF(a.Active),
			StopProcessing: boolToTF(a.StopProcessing),
		})
	}
	m.CreatedAt = strToTFNonEmpty(out.Attributes.CreatedAt)
	m.UpdatedAt = strToTFNonEmpty(out.Attributes.UpdatedAt)
}
