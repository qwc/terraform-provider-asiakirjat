package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"git.mmo.to/qwc-open/terraform-provider-asiakirjat/internal/client"
)

type orgResource struct{ configured }

func newOrgResource() resource.Resource { return &orgResource{} }

type orgModel struct {
	ID                 types.Int64  `tfsdk:"id"`
	Slug               types.String `tfsdk:"slug"`
	Name               types.String `tfsdk:"name"`
	Description        types.String `tfsdk:"description"`
	RetentionDays      types.Int64  `tfsdk:"retention_days"`
	VersionKeepPattern types.String `tfsdk:"version_keep_pattern"`
	ManagedBy          types.String `tfsdk:"managed_by"`
}

func (m *orgModel) toAPI(managedBy string) *client.Org {
	return &client.Org{
		ID: m.ID.ValueInt64(), Slug: m.Slug.ValueString(), Name: m.Name.ValueString(),
		Description: m.Description.ValueString(), RetentionDays: int64Ptr(m.RetentionDays),
		VersionKeepPattern: strPtr(m.VersionKeepPattern), ManagedBy: &managedBy,
	}
}

func (m *orgModel) fromAPI(o *client.Org) {
	m.ID = types.Int64Value(o.ID)
	m.Slug = types.StringValue(o.Slug)
	m.Name = types.StringValue(o.Name)
	m.Description = types.StringValue(o.Description)
	m.RetentionDays = int64Value(o.RetentionDays)
	m.VersionKeepPattern = strValue(o.VersionKeepPattern)
	m.ManagedBy = strValue(o.ManagedBy)
}

func (r *orgResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org"
}

func (r *orgResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An organization: a set of projects with shared retention defaults. A role granted on it applies to all its projects.",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"slug": schema.StringAttribute{
				Description: "Identifier in URLs and config.yaml. Derived from the name if unset. Cannot change: a new slug replaces the organization.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplaceIfConfigured(),
				},
			},
			"name": schema.StringAttribute{Required: true},
			"description": schema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString(""),
			},
			"retention_days": schema.Int64Attribute{
				Description: "Default retention for its projects, in days. Unset inherits the instance default; 0 keeps everything.",
				Optional:    true,
			},
			"version_keep_pattern": schema.StringAttribute{
				Description: "Default keep pattern (regex) for its projects. Unset inherits.",
				Optional:    true,
				Validators:  []validator.String{notEmpty{}},
			},
			"managed_by": schema.StringAttribute{
				Description: "What the web UI shows as managing it; the provider's managed_by.",
				Computed:    true,
			},
		},
	}
}

func (r *orgResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	r.planManagedBy(ctx, req, resp)
}

func (r *orgResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan orgModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := plan.toAPI(r.data.managedBy)
	if plan.Slug.IsUnknown() {
		in.Slug = ""
	}
	out, err := r.data.client.CreateOrg(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Creating organization", err.Error())
		return
	}
	plan.fromAPI(out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *orgResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state orgModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.data.client.GetOrg(ctx, state.ID.ValueInt64())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading organization", err.Error())
		return
	}
	state.fromAPI(out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *orgResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan orgModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.data.client.UpdateOrg(ctx, plan.toAPI(r.data.managedBy))
	if err != nil {
		resp.Diagnostics.AddError("Updating organization", err.Error())
		return
	}
	plan.fromAPI(out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *orgResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state orgModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.data.client.DeleteOrg(ctx, state.ID.ValueInt64()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting organization", err.Error())
	}
}

// ImportState takes the numeric ID or the slug.
func (r *orgResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := importID(req.ID, func(slug string) (int64, error) {
		o, err := r.data.client.FindOrg(ctx, slug)
		if err != nil {
			return 0, err
		}
		return o.ID, nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Importing organization", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}
