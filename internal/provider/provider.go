// Package provider implements the asiakirjat Terraform/OpenTofu provider.
package provider

import (
	"context"
	"os"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"git.mmo.to/qwc-open/terraform-provider-asiakirjat/internal/client"
)

const defaultManagedBy = "terraform"

var managedByPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// providerData is what Configure hands every resource and data source.
type providerData struct {
	client    *client.Client
	managedBy string
}

type asiakirjatProvider struct {
	version string
}

type providerModel struct {
	URL       types.String `tfsdk:"url"`
	Token     types.String `tfsdk:"token"`
	ManagedBy types.String `tfsdk:"managed_by"`
}

// New returns the provider factory providerserver.Serve expects.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &asiakirjatProvider{version: version} }
}

func (p *asiakirjatProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "asiakirjat"
	resp.Version = p.version
}

func (p *asiakirjatProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages organizations, projects, access groups and grants of an Asiakirjat instance through its management API.",
		Attributes: map[string]schema.Attribute{
			"url": schema.StringAttribute{
				Description: "Base URL of the instance, including any base path, e.g. https://docs.example.com. Defaults to ASIAKIRJAT_URL.",
				Optional:    true,
			},
			"token": schema.StringAttribute{
				Description: "A management token: global, with the manage scope, of an instance-administrator robot, e.g. the one set with ASIAKIRJAT_MANAGEMENT_TOKEN on the server. Defaults to ASIAKIRJAT_TOKEN.",
				Optional:    true,
				Sensitive:   true,
			},
			"managed_by": schema.StringAttribute{
				Description: "What objects are marked as managed by, shown in the web UI. Defaults to \"terraform\".",
				Optional:    true,
			},
		},
	}
}

func (p *asiakirjatProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if cfg.URL.IsUnknown() || cfg.Token.IsUnknown() {
		// Known only after another resource applies, e.g. the deployment.
		// Terraform calls Configure again once it is.
		return
	}

	url := firstSet(cfg.URL, "ASIAKIRJAT_URL")
	token := firstSet(cfg.Token, "ASIAKIRJAT_TOKEN")
	managedBy := cfg.ManagedBy.ValueString()
	if managedBy == "" {
		managedBy = defaultManagedBy
	}

	if url == "" {
		resp.Diagnostics.AddAttributeError(path.Root("url"), "Missing URL", "Set url in the provider block or ASIAKIRJAT_URL.")
	}
	if token == "" {
		resp.Diagnostics.AddAttributeError(path.Root("token"), "Missing token", "Set token in the provider block or ASIAKIRJAT_TOKEN.")
	}
	if !managedByPattern.MatchString(managedBy) {
		resp.Diagnostics.AddAttributeError(path.Root("managed_by"), "Invalid managed_by",
			"Use 1-64 lowercase letters, digits, dots, dashes or underscores.")
	}
	if resp.Diagnostics.HasError() {
		return
	}

	c := client.New(url, token)
	c.UserAgent = "terraform-provider-asiakirjat/" + p.version
	data := &providerData{client: c, managedBy: managedBy}
	resp.ResourceData = data
	resp.DataSourceData = data
}

func firstSet(v types.String, env string) string {
	if !v.IsNull() && v.ValueString() != "" {
		return v.ValueString()
	}
	return os.Getenv(env)
}

func (p *asiakirjatProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newOrgResource,
		newProjectResource,
		newAccessGroupResource,
		newAccessGrantResource,
	}
}

func (p *asiakirjatProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		newOrgDataSource,
		newProjectDataSource,
		newAccessGroupDataSource,
	}
}
