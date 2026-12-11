package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"git.mmo.to/qwc-open/terraform-provider-asiakirjat/internal/client"
)

type accessGrantResource struct{ configured }

func newAccessGrantResource() resource.Resource { return &accessGrantResource{} }

var _ resource.ResourceWithValidateConfig = &accessGrantResource{}

type accessGrantModel struct {
	ID        types.Int64  `tfsdk:"id"`
	GroupID   types.Int64  `tfsdk:"group_id"`
	User      types.String `tfsdk:"user"`
	OrgID     types.Int64  `tfsdk:"org_id"`
	ProjectID types.Int64  `tfsdk:"project_id"`
	Role      types.String `tfsdk:"role"`
	Source    types.String `tfsdk:"source"`
}

func (m *accessGrantModel) toAPI() *client.Grant {
	return &client.Grant{
		ID: m.ID.ValueInt64(), GroupID: int64Ptr(m.GroupID), User: strPtr(m.User),
		OrgID: int64Ptr(m.OrgID), ProjectID: int64Ptr(m.ProjectID), Role: m.Role.ValueString(),
	}
}

func (m *accessGrantModel) fromAPI(g *client.Grant) {
	m.ID = types.Int64Value(g.ID)
	m.GroupID = int64Value(g.GroupID)
	m.User = strValue(g.User)
	m.OrgID = int64Value(g.OrgID)
	m.ProjectID = int64Value(g.ProjectID)
	m.Role = types.StringValue(g.Role)
	m.Source = types.StringValue(g.Source)
}

func (r *accessGrantResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_access_grant"
}

func (r *accessGrantResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.Int64{int64planmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "Gives an access group or a user a role on an organization or a project. Set exactly one of group_id and user, and exactly one of org_id and project_id.",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"group_id": schema.Int64Attribute{
				Description: "The access group granted to.", Optional: true, PlanModifiers: replace,
			},
			"user": schema.StringAttribute{
				Description:   "The username granted to. The user must exist, which for LDAP and OAuth2 users means they have signed in once; prefer a group.",
				Optional:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"org_id": schema.Int64Attribute{
				Description: "The organization granted on; applies to all its projects.", Optional: true, PlanModifiers: replace,
			},
			"project_id": schema.Int64Attribute{
				Description: "The project granted on.", Optional: true, PlanModifiers: replace,
			},
			"role": schema.StringAttribute{
				Description: "viewer (can read), editor (can upload) or admin (can manage).",
				Required:    true,
			},
			"source": schema.StringAttribute{
				Description: "Who owns the grant on the server: api while Terraform manages it. config means config.yaml declared the same grant and took it over.",
				Computed:    true,
				// Planned as api, so a grant imported from the web UI shows
				// a change and the apply takes it over.
				PlanModifiers: []planmodifier.String{constantPlan{"api"}},
			},
		},
	}
}

func (r *accessGrantResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg accessGrantModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Unknown values (from resources not yet created) count as set.
	set := func(isNull bool) int {
		if isNull {
			return 0
		}
		return 1
	}
	if set(cfg.GroupID.IsNull())+set(cfg.User.IsNull()) != 1 {
		resp.Diagnostics.AddAttributeError(path.Root("group_id"), "Grant needs one subject", "Set exactly one of group_id and user.")
	}
	if set(cfg.OrgID.IsNull())+set(cfg.ProjectID.IsNull()) != 1 {
		resp.Diagnostics.AddAttributeError(path.Root("org_id"), "Grant needs one scope", "Set exactly one of org_id and project_id.")
	}
	if !cfg.Role.IsNull() && !cfg.Role.IsUnknown() {
		switch cfg.Role.ValueString() {
		case "viewer", "editor", "admin":
		default:
			resp.Diagnostics.AddAttributeError(path.Root("role"), "Unknown role", "Use viewer, editor or admin.")
		}
	}
}

func (r *accessGrantResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan accessGrantModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.data.client.CreateGrant(ctx, plan.toAPI())
	if err != nil {
		resp.Diagnostics.AddError("Creating access grant", err.Error())
		return
	}
	plan.fromAPI(out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *accessGrantResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state accessGrantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.data.client.GetGrant(ctx, state.ID.ValueInt64())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading access grant", err.Error())
		return
	}
	if out.Source == "config" {
		resp.Diagnostics.AddWarning("Access grant is declared in config.yaml",
			"config.yaml declares the same grant and owns it now, so Terraform cannot change or revoke it. "+
				"Remove it from config.yaml, or from this configuration with a removed block or terraform state rm.")
	}
	state.fromAPI(out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *accessGrantResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan accessGrantModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.data.client.UpdateGrant(ctx, plan.toAPI())
	if err != nil {
		resp.Diagnostics.AddError("Updating access grant", err.Error())
		return
	}
	plan.fromAPI(out)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *accessGrantResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state accessGrantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.data.client.DeleteGrant(ctx, state.ID.ValueInt64()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting access grant", err.Error())
	}
}

// ImportState takes the grant's numeric ID, as listed by
// GET /api/manage/grants?project_id=... on the server.
func (r *accessGrantResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := importID(req.ID, nil)
	if err != nil {
		resp.Diagnostics.AddError("Importing access grant", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}
