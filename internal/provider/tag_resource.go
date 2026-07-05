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

var _ resource.Resource = &tagResource{}
var _ resource.ResourceWithConfigure = &tagResource{}
var _ resource.ResourceWithImportState = &tagResource{}

func NewTagResource() resource.Resource { return &tagResource{} }

type tagResource struct {
	client *firefly.Client
}

type tagModel struct {
	ID          types.String                    `tfsdk:"id"`
	Tag         types.String                    `tfsdk:"tag"`
	Date        types.String                    `tfsdk:"date"`
	Description fireflytypes.TrimmedStringValue `tfsdk:"description"`
	Latitude    types.Float64                   `tfsdk:"latitude"`
	Longitude   types.Float64                   `tfsdk:"longitude"`
	ZoomLevel   types.Int64                     `tfsdk:"zoom_level"`
	CreatedAt   types.String                    `tfsdk:"created_at"`
	UpdatedAt   types.String                    `tfsdk:"updated_at"`
}

func (r *tagResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tag"
}

func (r *tagResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A Firefly III tag. Referenced by numeric ID; the `tag` attribute is the human-readable label and may be renamed.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Firefly tag numeric ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"tag": schema.StringAttribute{
				Description: "Tag label, shown in the Firefly UI. Must be unique.",
				Required:    true,
			},
			"date": schema.StringAttribute{
				Description: "Date the tag is applicable to, formatted YYYY-MM-DD. Optional.",
				Optional:    true,
			},
			"description": schema.StringAttribute{
				Description: "Free-form description. Trailing whitespace is stripped by Firefly on write; the custom string type absorbs the round-trip.",
				Optional:    true,
				CustomType:  fireflytypes.TrimmedStringType{},
			},
			"latitude":   schema.Float64Attribute{Description: "Latitude for map placement.", Optional: true},
			"longitude":  schema.Float64Attribute{Description: "Longitude for map placement.", Optional: true},
			"zoom_level": schema.Int64Attribute{Description: "Map zoom level (provider-specific).", Optional: true},
			"created_at": schema.StringAttribute{Computed: true},
			"updated_at": schema.StringAttribute{Computed: true},
		},
	}
}

func (r *tagResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c, ok := clientFromResourceData(req, resp); ok {
		r.client = c
	}
}

func (r *tagResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan tagModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.CreateTag(ctx, tagToAPI(plan))
	if err != nil {
		resp.Diagnostics.AddError("Create tag failed", err.Error())
		return
	}
	tagToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *tagResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state tagModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.GetTag(ctx, state.ID.ValueString())
	if err != nil {
		if firefly.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Read tag failed", err.Error())
		return
	}
	tagToState(out, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *tagResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan tagModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.UpdateTag(ctx, plan.ID.ValueString(), tagToAPI(plan))
	if err != nil {
		resp.Diagnostics.AddError("Update tag failed", err.Error())
		return
	}
	tagToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *tagResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state tagModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteTag(ctx, state.ID.ValueString()); err != nil && !firefly.IsNotFound(err) {
		resp.Diagnostics.AddError("Delete tag failed", err.Error())
	}
}

func (r *tagResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func tagToAPI(m tagModel) firefly.Tag {
	return firefly.Tag{
		Tag:         m.Tag.ValueString(),
		Date:        strFromTF(m.Date),
		Description: m.Description.AsPointer(),
		Latitude:    float64FromTF(m.Latitude),
		Longitude:   float64FromTF(m.Longitude),
		ZoomLevel:   intFromTF(m.ZoomLevel),
	}
}

func tagToState(out firefly.Item[firefly.Tag], m *tagModel) {
	m.ID = types.StringValue(out.ID)
	m.Tag = types.StringValue(out.Attributes.Tag)
	m.Date = strToTF(out.Attributes.Date)
	m.Description = fireflytypes.NewTrimmedStringPointerValue(out.Attributes.Description)
	m.Latitude = float64ToTF(out.Attributes.Latitude)
	m.Longitude = float64ToTF(out.Attributes.Longitude)
	m.ZoomLevel = intToTF(out.Attributes.ZoomLevel)
	m.CreatedAt = strToTFNonEmpty(out.Attributes.CreatedAt)
	m.UpdatedAt = strToTFNonEmpty(out.Attributes.UpdatedAt)
}
