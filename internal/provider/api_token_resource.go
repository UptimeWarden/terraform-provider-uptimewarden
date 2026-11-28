package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uptimewarden/terraform-provider-uptimewarden/internal/client"
)

var _ resource.Resource = &apiTokenResource{}
var _ resource.ResourceWithImportState = &apiTokenResource{}
var _ resource.ResourceWithModifyPlan = &apiTokenResource{}

// NewAPITokenResource is registered in provider.go.
func NewAPITokenResource() resource.Resource { return &apiTokenResource{} }

// apiTokenResource manages /api/v1/api-tokens.
type apiTokenResource struct{ client *client.Client }

type apiTokenModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Permissions types.Set    `tfsdk:"permissions"`
	ExpiresAt   types.String `tfsdk:"expires_at"`
	Token       types.String `tfsdk:"token"`
	Prefix      types.String `tfsdk:"prefix"`
	IsActive    types.Bool   `tfsdk:"is_active"`
	CreatedAt   types.String `tfsdk:"created_at"`
}

func (r *apiTokenResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_token"
}

func (r *apiTokenResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keepStr := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an UptimeWarden API token (`/api/v1/api-tokens`), e.g. a narrow token for a CI job. " +
			"Requires the `api_tokens:read` and `api_tokens:write` permissions. A token made here can only carry " +
			"permissions the provider's own token has (never `admin`) and cannot outlive it. The token value is " +
			"returned once, on create, and is kept in state: protect the state file.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{MarkdownDescription: "Public ID of the token (ULID).", Computed: true, PlanModifiers: keepStr},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name (1-100 characters). Can be changed in place.", Required: true,
				Validators: []validator.String{stringvalidator.LengthBetween(1, 100)},
			},
			"permissions": schema.SetAttribute{
				MarkdownDescription: "Permissions, e.g. `monitors:read`, `incidents:read`. Changing them replaces the token.",
				ElementType:         types.StringType, Required: true,
				PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace()},
			},
			"expires_at": schema.StringAttribute{
				MarkdownDescription: "Expiry, RFC 3339 (e.g. `2027-01-01T00:00:00Z`). Default: the provider token's expiry, or none " +
					"when it has none. Changing it replaces the token.",
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), sameInstantKeepsState{}, stringplanmodifier.RequiresReplaceIf(
					func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
						resp.RequiresReplace = !req.ConfigValue.IsNull() && !req.ConfigValue.IsUnknown() &&
							!sameInstant(req.ConfigValue.ValueString(), req.StateValue.ValueString())
					}, "Changing the expiry replaces the token.", "Changing the expiry replaces the token.")},
				Validators: []validator.String{rfc3339Validator{}},
			},
			"token": schema.StringAttribute{
				MarkdownDescription: "The token (`uptw_...`). Known only to the Terraform run that created it; null after import.",
				Computed:            true, Sensitive: true, PlanModifiers: keepStr,
			},
			"prefix": schema.StringAttribute{MarkdownDescription: "The token's visible prefix.", Computed: true, PlanModifiers: keepStr},
			"is_active": schema.BoolAttribute{
				MarkdownDescription: "Whether the token works. A token switched off (for instance by a password reset) cannot be " +
					"switched back on; Terraform then replaces it.",
				Computed: true,
			},
			"created_at": schema.StringAttribute{MarkdownDescription: "Creation time.", Computed: true, PlanModifiers: keepStr},
		},
	}
}

type rfc3339Validator struct{}

func (rfc3339Validator) Description(context.Context) string { return "must be an RFC 3339 time" }
func (v rfc3339Validator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}
func (rfc3339Validator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := time.Parse(time.RFC3339, req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid expires_at", "expires_at must be an RFC 3339 time such as 2027-01-01T00:00:00Z.")
	}
}

func (r *apiTokenResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c := configureClient(req, resp); c != nil {
		r.client = c
	}
}

// ModifyPlan replaces a token that has been switched off: the API refuses to
// switch it back on.
func (r *apiTokenResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	if req.State.Raw.IsNull() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("is_active"), true)...)
		return
	}
	// An imported token has no value in state; it never gets one.
	var token types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("token"), &token)...)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("token"), token)...)
	var active types.Bool
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("is_active"), &active)...)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("is_active"), true)...)
	if !active.IsNull() && !active.ValueBool() {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("is_active"))
	}
}

func apiTokenToState(t *client.APIToken, m *apiTokenModel) {
	m.ID = types.StringValue(t.PublicID)
	m.Name = types.StringValue(t.Name)
	m.Permissions = stringSet(t.Permissions)
	m.ExpiresAt = timeState(t.ExpiresAt, m.ExpiresAt)
	m.Prefix = types.StringValue(t.Prefix)
	m.IsActive = types.BoolValue(t.IsActive)
	m.CreatedAt = types.StringValue(t.CreatedAt)
	if m.Token.IsUnknown() {
		m.Token = types.StringNull()
	}
}

func (r *apiTokenResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan apiTokenModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	perms, d := setStrings(ctx, plan.Permissions)
	resp.Diagnostics.Append(d...)
	var expires *string
	if isSet(plan.ExpiresAt) {
		v := plan.ExpiresAt.ValueString()
		expires = &v
	}
	created, err := r.client.CreateAPIToken(ctx, plan.Name.ValueString(), perms, expires)
	if err != nil {
		resp.Diagnostics.AddError("Error creating API token", err.Error())
		return
	}
	plan.Token = types.StringValue(created.PlainToken)
	apiTokenToState(&created.Token, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *apiTokenResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state apiTokenModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	t, err := r.client.GetAPIToken(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFoundErr(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading API token", err.Error())
		return
	}
	apiTokenToState(t, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update changes the name, the only attribute that changes in place.
func (r *apiTokenResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, prior apiTokenModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := prior.ID.ValueString()
	var t *client.APIToken
	var err error
	if plan.Name.Equal(prior.Name) {
		t, err = r.client.GetAPIToken(ctx, id)
	} else {
		t, err = r.client.RenameAPIToken(ctx, id, plan.Name.ValueString())
	}
	if err != nil {
		resp.Diagnostics.AddError("Error updating API token", err.Error())
		return
	}
	plan.Token = prior.Token
	if plan.ExpiresAt.IsUnknown() {
		plan.ExpiresAt = prior.ExpiresAt
	}
	apiTokenToState(t, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *apiTokenResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state apiTokenModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteAPIToken(ctx, state.ID.ValueString()); err != nil && !client.IsNotFoundErr(err) {
		resp.Diagnostics.AddError("Error deleting API token", err.Error())
	}
}

// ImportState supports `terraform import uptimewarden_api_token.x <publicId>`.
// `token` imports as null: the API never returns it again.
func (r *apiTokenResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	t, err := r.client.GetAPIToken(ctx, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error importing API token", err.Error())
		return
	}
	state := apiTokenModel{Token: types.StringNull(), ExpiresAt: types.StringNull()}
	apiTokenToState(t, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// sameInstantKeepsState plans the state's value when the configuration names
// the same instant in another form ("2027-06-01T00:00:00+03:00" against the
// API's "2027-05-31T21:00:00.000Z"), so an imported or refreshed token shows
// no change.
type sameInstantKeepsState struct{}

func (sameInstantKeepsState) Description(context.Context) string {
	return "Keeps the state's value when the configuration names the same instant."
}

func (m sameInstantKeepsState) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (sameInstantKeepsState) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || req.StateValue.IsNull() || req.StateValue.IsUnknown() {
		return
	}
	if sameInstant(req.ConfigValue.ValueString(), req.StateValue.ValueString()) {
		resp.PlanValue = req.StateValue
	}
}
