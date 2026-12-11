package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Data sources look up objects that exist already, e.g. ones created in the
// web UI or by config.yaml, by slug or name.

func computedString(desc string) schema.StringAttribute {
	return schema.StringAttribute{Computed: true, Description: desc}
}

func computedInt64(desc string) schema.Int64Attribute {
	return schema.Int64Attribute{Computed: true, Description: desc}
}

// asiakirjat_org

type orgDataSource struct{ configuredDataSource }

func newOrgDataSource() datasource.DataSource { return &orgDataSource{} }

func (d *orgDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org"
}

func (d *orgDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up an organization by slug, e.g. \"default\".",
		Attributes: map[string]schema.Attribute{
			"slug":                 schema.StringAttribute{Required: true},
			"id":                   computedInt64(""),
			"name":                 computedString(""),
			"description":          computedString(""),
			"retention_days":       computedInt64("Null when inherited."),
			"version_keep_pattern": computedString("Null when inherited."),
			"managed_by":           computedString("Null when managed in the web UI."),
		},
	}
}

func (d *orgDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m orgModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	o, err := d.data.client.FindOrg(ctx, m.Slug.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Looking up organization", err.Error())
		return
	}
	m.fromAPI(o)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// asiakirjat_project

type projectDataSource struct{ configuredDataSource }

func newProjectDataSource() datasource.DataSource { return &projectDataSource{} }

type projectDataModel struct {
	ID                      types.Int64  `tfsdk:"id"`
	Slug                    types.String `tfsdk:"slug"`
	Name                    types.String `tfsdk:"name"`
	Description             types.String `tfsdk:"description"`
	OrgID                   types.Int64  `tfsdk:"org_id"`
	Exposure                types.String `tfsdk:"exposure"`
	RetentionDays           types.Int64  `tfsdk:"retention_days"`
	VersionKeepPattern      types.String `tfsdk:"version_keep_pattern"`
	VersionImmutablePattern types.String `tfsdk:"version_immutable_pattern"`
	ManagedBy               types.String `tfsdk:"managed_by"`
	VersionCount            types.Int64  `tfsdk:"version_count"`
}

func (d *projectDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (d *projectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up a project by slug.",
		Attributes: map[string]schema.Attribute{
			"slug":                      schema.StringAttribute{Required: true},
			"id":                        computedInt64(""),
			"name":                      computedString(""),
			"description":               computedString(""),
			"org_id":                    computedInt64(""),
			"exposure":                  computedString("public, authenticated or granted."),
			"retention_days":            computedInt64("Null when inherited."),
			"version_keep_pattern":      computedString("Null when inherited."),
			"version_immutable_pattern": computedString("Null when inherited."),
			"managed_by":                computedString("Null when managed in the web UI."),
			"version_count":             computedInt64(""),
		},
	}
}

func (d *projectDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m projectDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := d.data.client.FindProject(ctx, m.Slug.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Looking up project", err.Error())
		return
	}
	var full projectModel
	full.fromAPI(p)
	m = projectDataModel{
		ID: full.ID, Slug: full.Slug, Name: full.Name, Description: full.Description, OrgID: full.OrgID,
		Exposure: full.Exposure, RetentionDays: full.RetentionDays, VersionKeepPattern: full.VersionKeepPattern,
		VersionImmutablePattern: full.VersionImmutablePattern, ManagedBy: full.ManagedBy, VersionCount: full.VersionCount,
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// asiakirjat_access_group

type accessGroupDataSource struct{ configuredDataSource }

func newAccessGroupDataSource() datasource.DataSource { return &accessGroupDataSource{} }

type accessGroupDataModel struct {
	ID           types.Int64  `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Description  types.String `tfsdk:"description"`
	Members      types.Set    `tfsdk:"members"`
	OtherMembers types.Set    `tfsdk:"other_members"`
	GrantCount   types.Int64  `tfsdk:"grant_count"`
	ManagedBy    types.String `tfsdk:"managed_by"`
}

func memberSetSchema(withSource bool, desc string) schema.SetNestedAttribute {
	attrs := map[string]schema.Attribute{
		"type":       computedString("user, ldap_group or oauth2_group."),
		"identifier": computedString(""),
	}
	if withSource {
		attrs["source"] = computedString("manual or config.")
	}
	return schema.SetNestedAttribute{
		Computed: true, Description: desc,
		NestedObject: schema.NestedAttributeObject{Attributes: attrs},
	}
}

func (d *accessGroupDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_access_group"
}

func (d *accessGroupDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up an access group by name, e.g. one declared in config.yaml, to grant it access.",
		Attributes: map[string]schema.Attribute{
			"name":          schema.StringAttribute{Required: true},
			"id":            computedInt64(""),
			"description":   computedString(""),
			"members":       memberSetSchema(false, "Members owned by the management API."),
			"other_members": memberSetSchema(true, "Members added in the web UI or by config.yaml."),
			"grant_count":   computedInt64(""),
			"managed_by":    computedString("Null when managed in the web UI."),
		},
	}
}

func (d *accessGroupDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m accessGroupDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := d.data.client.FindGroup(ctx, m.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Looking up access group", err.Error())
		return
	}
	var full accessGroupModel
	resp.Diagnostics.Append(full.fromAPI(g)...)
	m = accessGroupDataModel{
		ID: full.ID, Name: full.Name, Description: full.Description, Members: full.Members,
		OtherMembers: full.OtherMembers, GrantCount: full.GrantCount, ManagedBy: full.ManagedBy,
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
