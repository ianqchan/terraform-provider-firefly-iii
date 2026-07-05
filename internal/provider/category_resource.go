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

var _ resource.Resource = &categoryResource{}
var _ resource.ResourceWithConfigure = &categoryResource{}
var _ resource.ResourceWithImportState = &categoryResource{}

func NewCategoryResource() resource.Resource { return &categoryResource{} }

type categoryResource struct {
	client *firefly.Client
}

type categoryModel struct {
	ID        types.String                    `tfsdk:"id"`
	Name      types.String                    `tfsdk:"name"`
	Notes     fireflytypes.TrimmedStringValue `tfsdk:"notes"`
	CreatedAt types.String                    `tfsdk:"created_at"`
	UpdatedAt types.String                    `tfsdk:"updated_at"`
}

func (r *categoryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_category"
}

func (r *categoryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A Firefly III transaction category.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Firefly category ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Category name. Must be unique within a Firefly user.",
				Required:    true,
			},
			"notes": schema.StringAttribute{
				Description: "Free-form notes attached to the category. Trailing whitespace is stripped by Firefly on write; the provider's custom string type treats \"foo\" and \"foo\\n\" as equivalent so heredoc configs don't churn.",
				Optional:    true,
				CustomType:  fireflytypes.TrimmedStringType{},
			},
			"created_at": schema.StringAttribute{
				Description: "ISO 8601 creation timestamp.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "ISO 8601 last-update timestamp.",
				Computed:    true,
			},
		},
	}
}

func (r *categoryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, ok := clientFromResourceData(req, resp)
	if ok {
		r.client = c
	}
}

func (r *categoryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan categoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := firefly.Category{
		Name:  plan.Name.ValueString(),
		Notes: plan.Notes.AsPointer(),
	}
	out, err := r.client.CreateCategory(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Create category failed", err.Error())
		return
	}
	categoryToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *categoryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state categoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.client.GetCategory(ctx, state.ID.ValueString())
	if err != nil {
		if firefly.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Read category failed", err.Error())
		return
	}
	categoryToState(out, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *categoryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan categoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := firefly.Category{
		Name:  plan.Name.ValueString(),
		Notes: plan.Notes.AsPointer(),
	}
	out, err := r.client.UpdateCategory(ctx, plan.ID.ValueString(), in)
	if err != nil {
		resp.Diagnostics.AddError("Update category failed", err.Error())
		return
	}
	categoryToState(out, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *categoryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state categoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteCategory(ctx, state.ID.ValueString()); err != nil && !firefly.IsNotFound(err) {
		resp.Diagnostics.AddError("Delete category failed", err.Error())
	}
}

func (r *categoryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func categoryToState(out firefly.Item[firefly.Category], m *categoryModel) {
	m.ID = types.StringValue(out.ID)
	m.Name = types.StringValue(out.Attributes.Name)
	m.Notes = fireflytypes.NewTrimmedStringPointerValue(out.Attributes.Notes)
	m.CreatedAt = strToTFNonEmpty(out.Attributes.CreatedAt)
	m.UpdatedAt = strToTFNonEmpty(out.Attributes.UpdatedAt)
}
