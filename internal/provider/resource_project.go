package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"git.mmo.to/qwc-open/terraform-provider-asiakirjat/internal/client"
)

type projectResource struct{ configured }

func newProjectResource() resource.Resource { return &projectResource{} }

type projectModel struct {
	ID                      types.Int64  `tfsdk:"id"`
	Slug                    types.String `tfsdk:"slug"`
	Name                    types.String `tfsdk:"name"`
	Description             types.String `tfsdk:"description"`
	OrgID                   types.Int64  `tfsdk:"org_id"`
	Exposure                types.String `tfsdk:"exposure"`
	RetentionDays           types.Int64  `tfsdk:"retention_days"`
	VersionKeepPattern      types.String `tfsdk:"version_keep_pattern"`
	VersionImmutablePattern types.String `tfsdk:"version_immutable_pattern"`
	ForceDestroy            types.Bool   `tfsdk:"force_destroy"`
	ManagedBy               types.String `tfsdk:"managed_by"`
	VersionCount            types.Int64  `tfsdk:"version_count"`
}

func (m *projectModel) toAPI(managedBy string) *client.Project {
	name := m.Name.ValueString()
	if m.Name.IsUnknown() {
		name = "" // the server names it after the slug
	}
	return &client.Project{
		ID: m.ID.ValueInt64(), Slug: m.Slug.ValueString(), Name: name,
		Description: m.Description.ValueString(), OrgID: int64Ptr(m.OrgID),
		Exposure: m.Exposure.ValueString(), RetentionDays: int64Ptr(m.RetentionDays),
		VersionKeepPattern:      strPtr(m.VersionKeepPattern),
		VersionImmutablePattern: strPtr(m.VersionImmutablePattern),
		ManagedBy:               &managedBy,
	}
}

// fromAPI copies the server's view. force_destroy exists only in Terraform
// and is left as it is.
func (m *projectModel) fromAPI(p *client.Project) {
	m.ID = types.Int64Value(p.ID)
	m.Slug = types.StringValue(p.Slug)
	m.Name = types.StringValue(p.Name)
	m.Description = types.StringValue(p.Description)
	m.OrgID = int64Value(p.OrgID)
	m.Exposure = types.StringValue(p.Exposure)
	m.RetentionDays = int64Value(p.RetentionDays)
	m.VersionKeepPattern = strValue(p.VersionKeepPattern)
	m.VersionImmutablePattern = strValue(p.VersionImmutablePattern)
	m.ManagedBy = strValue(p.ManagedBy)
	m.VersionCount = types.Int64Value(p.VersionCount)
	if m.ForceDestroy.IsNull() || m.ForceDestroy.IsUnknown() {
		m.ForceDestroy = types.BoolValue(false)
	}
}

func (r *projectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (r *projectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A documentation project's settings. Its versions are uploaded by CI and are not managed here.",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"slug": schema.StringAttribute{
				Description: "Identifier in URLs. Changing it renames the project in place: its documentation moves and old links stop working.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "Display name. Defaults to the slug.",
				Optional:    true,
				Computed:    true,
			},
			"description": schema.StringAttribute{
				Description: "Markdown shown on the project page.",
				Optional:    true, Computed: true, Default: stringdefault.StaticString(""),
			},
			"org_id": schema.Int64Attribute{
				Description:   "Organization it belongs to. Unset puts it in the default organization.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"exposure": schema.StringAttribute{
				Description: "public, authenticated, or granted (only who is granted access).",
				Optional:    true, Computed: true, Default: stringdefault.StaticString("granted"),
			},
			"retention_days": schema.Int64Attribute{
				Description: "Days before versions not matching the keep pattern expire. Unset inherits; 0 keeps everything.",
				Optional:    true,
			},
			"version_keep_pattern": schema.StringAttribute{
				Description: "Versions whose tag matches this regex are kept indefinitely. Unset inherits.",
				Optional:    true,
				Validators:  []validator.String{notEmpty{}},
			},
			"version_immutable_pattern": schema.StringAttribute{
				Description: "Versions whose tag matches this regex cannot be overwritten. Unset inherits the instance setting.",
				Optional:    true,
				Validators:  []validator.String{notEmpty{}},
			},
			"force_destroy": schema.BoolAttribute{
				Description: "Allow destroying the project while it still holds versions, deleting its documentation. Off by default, so a configuration change does not delete documentation by accident.",
				Optional:    true, Computed: true, Default: booldefault.StaticBool(false),
			},
			"managed_by": schema.StringAttribute{
				Description: "What the web UI shows as managing it; the provider's managed_by.",
				Computed:    true,
			},
			"version_count": schema.Int64Attribute{
				Description: "How many versions it holds. Changes as CI uploads.",
				Computed:    true,
			},
		},
	}
}

func (r *projectResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	r.planManagedBy(ctx, req, resp)
}

func (r *projectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan projectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.data.client.CreateProject(ctx, plan.toAPI(r.data.managedBy))
	if err != nil {
		resp.Diagnostics.AddError("Creating project", err.Error())
		return
	}
	plan.fromAPI(out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *projectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state projectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.data.client.GetProject(ctx, state.ID.ValueInt64())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading project", err.Error())
		return
	}
	state.fromAPI(out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *projectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan projectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.data.client.UpdateProject(ctx, plan.toAPI(r.data.managedBy))
	if err != nil {
		resp.Diagnostics.AddError("Updating project", err.Error())
		return
	}
	plan.fromAPI(out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *projectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state projectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.data.client.DeleteProject(ctx, state.ID.ValueInt64(), state.ForceDestroy.ValueBool())
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting project", err.Error()+
			"\n\nA project that holds versions is only destroyed with force_destroy = true, which deletes its documentation.")
	}
}

// ImportState takes the numeric ID or the slug.
func (r *projectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := importID(req.ID, func(slug string) (int64, error) {
		p, err := r.data.client.FindProject(ctx, slug)
		if err != nil {
			return 0, err
		}
		return p.ID, nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Importing project", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("force_destroy"), false)...)
}
