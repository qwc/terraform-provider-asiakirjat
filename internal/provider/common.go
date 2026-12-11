package provider

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// configured is embedded by every resource and data source: it receives the
// provider's client.
type configured struct {
	data *providerData
}

func (c *configured) configure(raw any, diags *diag.Diagnostics) {
	if raw == nil {
		return // provider not configured yet, e.g. during validation
	}
	data, ok := raw.(*providerData)
	if !ok {
		diags.AddError("Unexpected provider data", fmt.Sprintf("got %T", raw))
		return
	}
	c.data = data
}

func (c *configured) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c.configure(req.ProviderData, &resp.Diagnostics)
}

type configuredDataSource struct{ configured }

func (c *configuredDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c.configure(req.ProviderData, &resp.Diagnostics)
}

func strPtr(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

func int64Ptr(v types.Int64) *int64 {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	n := v.ValueInt64()
	return &n
}

func strValue(p *string) types.String {
	if p == nil {
		return types.StringNull()
	}
	return types.StringValue(*p)
}

func int64Value(p *int64) types.Int64 {
	if p == nil {
		return types.Int64Null()
	}
	return types.Int64Value(*p)
}

// importID reads an import ID that is either a numeric ID or, for
// resources that have one, a slug or name to look up.
func importID(raw string, lookup func(string) (int64, error)) (int64, error) {
	if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
		return id, nil
	}
	if lookup == nil {
		return 0, fmt.Errorf("expected a numeric ID, got %q", raw)
	}
	return lookup(raw)
}

// planManagedBy plans managed_by as the provider's value, so an object
// handed back in the web UI shows as drift and is marked again on apply.
//
// It is a resource-level ModifyPlan rather than an attribute plan modifier
// because only the resource instance is configured: the framework builds
// schemas from a separate instance, so a modifier holding a pointer to it
// would never see the provider's settings.
func (c *configured) planManagedBy(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || c.data == nil {
		return // destroying, or the provider is not configured yet
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("managed_by"), c.data.managedBy)...)
}

// constantPlan plans a computed string as a fixed value.
type constantPlan struct{ value string }

func (c constantPlan) Description(context.Context) string { return "Always " + c.value + "." }

func (c constantPlan) MarkdownDescription(ctx context.Context) string { return c.Description(ctx) }

func (c constantPlan) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.Plan.Raw.IsNull() {
		resp.PlanValue = types.StringValue(c.value)
	}
}

// notEmpty refuses "" for fields where the server reads empty as null: a
// configured "" would come back as null and never match.
type notEmpty struct{}

func (notEmpty) Description(context.Context) string {
	return "Must not be empty; leave it unset (null) to inherit."
}

func (n notEmpty) MarkdownDescription(ctx context.Context) string { return n.Description(ctx) }

func (notEmpty) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !req.ConfigValue.IsNull() && !req.ConfigValue.IsUnknown() && req.ConfigValue.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Empty value", "Leave it unset (null) to inherit instead of setting \"\".")
	}
}
