package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"git.mmo.to/qwc-open/terraform-provider-asiakirjat/internal/client"
)

type accessGroupResource struct{ configured }

func newAccessGroupResource() resource.Resource { return &accessGroupResource{} }

var memberAttrTypes = map[string]attr.Type{
	"type":       types.StringType,
	"identifier": types.StringType,
}

var otherMemberAttrTypes = map[string]attr.Type{
	"type":       types.StringType,
	"identifier": types.StringType,
	"source":     types.StringType,
}

type accessGroupModel struct {
	ID           types.Int64  `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Description  types.String `tfsdk:"description"`
	Members      types.Set    `tfsdk:"members"`
	OtherMembers types.Set    `tfsdk:"other_members"`
	GrantCount   types.Int64  `tfsdk:"grant_count"`
	ForceDestroy types.Bool   `tfsdk:"force_destroy"`
	ManagedBy    types.String `tfsdk:"managed_by"`
}

type memberModel struct {
	Type       types.String `tfsdk:"type"`
	Identifier types.String `tfsdk:"identifier"`
}

func (m *accessGroupModel) toAPI(ctx context.Context, managedBy string) (*client.Group, diag.Diagnostics) {
	var members []memberModel
	diags := m.Members.ElementsAs(ctx, &members, false)
	g := &client.Group{
		ID: m.ID.ValueInt64(), Name: m.Name.ValueString(), Description: m.Description.ValueString(),
		Members: make([]client.GroupMember, 0, len(members)), ManagedBy: &managedBy,
	}
	for _, mm := range members {
		g.Members = append(g.Members, client.GroupMember{Type: mm.Type.ValueString(), Identifier: mm.Identifier.ValueString()})
	}
	return g, diags
}

func memberSet(members []client.GroupMember, withSource bool) (types.Set, diag.Diagnostics) {
	attrTypes := memberAttrTypes
	if withSource {
		attrTypes = otherMemberAttrTypes
	}
	values := make([]attr.Value, 0, len(members))
	var diags diag.Diagnostics
	for _, m := range members {
		fields := map[string]attr.Value{
			"type":       types.StringValue(m.Type),
			"identifier": types.StringValue(m.Identifier),
		}
		if withSource {
			fields["source"] = types.StringValue(m.Source)
		}
		v, d := types.ObjectValue(attrTypes, fields)
		diags.Append(d...)
		values = append(values, v)
	}
	set, d := types.SetValue(types.ObjectType{AttrTypes: attrTypes}, values)
	diags.Append(d...)
	return set, diags
}

func (m *accessGroupModel) fromAPI(g *client.Group) diag.Diagnostics {
	var diags diag.Diagnostics
	m.ID = types.Int64Value(g.ID)
	m.Name = types.StringValue(g.Name)
	m.Description = types.StringValue(g.Description)
	var d diag.Diagnostics
	m.Members, d = memberSet(g.Members, false)
	diags.Append(d...)
	m.OtherMembers, d = memberSet(g.OtherMembers, true)
	diags.Append(d...)
	m.GrantCount = types.Int64Value(g.GrantCount)
	m.ManagedBy = strValue(g.ManagedBy)
	if m.ForceDestroy.IsNull() || m.ForceDestroy.IsUnknown() {
		m.ForceDestroy = types.BoolValue(false)
	}
	return diags
}

func (r *accessGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_access_group"
}

func (r *accessGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A named set of people: users, LDAP groups and OAuth2 groups. It grants nothing by itself; use asiakirjat_access_grant.",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Description: "Unique name. config.yaml refers to groups by name.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString(""),
			},
			"members": schema.SetNestedAttribute{
				Description: "The members Terraform manages. Members added in the web UI or by config.yaml are left alone and listed in other_members.",
				Optional:    true,
				Computed:    true,
				Default:     setdefault.StaticValue(types.SetValueMust(types.ObjectType{AttrTypes: memberAttrTypes}, nil)),
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							Description: "user, ldap_group or oauth2_group.",
							Required:    true,
						},
						"identifier": schema.StringAttribute{
							Description: "A username, an LDAP group DN, or an OAuth2 group name.",
							Required:    true,
						},
					},
				},
			},
			"other_members": schema.SetNestedAttribute{
				Description: "Members added in the web UI (source manual) or by config.yaml (source config). Read-only.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type":       schema.StringAttribute{Computed: true},
						"identifier": schema.StringAttribute{Computed: true},
						"source":     schema.StringAttribute{Computed: true},
					},
				},
			},
			"grant_count": schema.Int64Attribute{
				Description: "How many organizations and projects the group has access to.",
				Computed:    true,
			},
			"force_destroy": schema.BoolAttribute{
				Description: "Allow destroying the group while it still grants access; its grants are revoked with it.",
				Optional:    true, Computed: true, Default: booldefault.StaticBool(false),
			},
			"managed_by": schema.StringAttribute{
				Description: "What the web UI shows as managing it; the provider's managed_by.",
				Computed:    true,
			},
		},
	}
}

func (r *accessGroupResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	r.planManagedBy(ctx, req, resp)
}

func (r *accessGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan accessGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in, d := plan.toAPI(ctx, r.data.managedBy)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.data.client.CreateGroup(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Creating access group", err.Error())
		return
	}
	resp.Diagnostics.Append(plan.fromAPI(out)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *accessGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state accessGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.data.client.GetGroup(ctx, state.ID.ValueInt64())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading access group", err.Error())
		return
	}
	resp.Diagnostics.Append(state.fromAPI(out)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *accessGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan accessGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in, d := plan.toAPI(ctx, r.data.managedBy)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, err := r.data.client.UpdateGroup(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Updating access group", err.Error())
		return
	}
	resp.Diagnostics.Append(plan.fromAPI(out)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *accessGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state accessGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.data.client.DeleteGroup(ctx, state.ID.ValueInt64(), state.ForceDestroy.ValueBool())
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Deleting access group", err.Error()+
			"\n\nA group that still grants access is only destroyed with force_destroy = true, which revokes those grants.")
	}
}

// ImportState takes the numeric ID or the group's name.
func (r *accessGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := importID(req.ID, func(name string) (int64, error) {
		g, err := r.data.client.FindGroup(ctx, name)
		if err != nil {
			return 0, err
		}
		return g.ID, nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Importing access group", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("force_destroy"), false)...)
}
