package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uptimewarden/terraform-provider-uptimewarden/internal/client"
)

var _ resource.Resource = &webhookConfigResource{}
var _ resource.ResourceWithImportState = &webhookConfigResource{}
var _ resource.ResourceWithModifyPlan = &webhookConfigResource{}

// NewWebhookConfigResource is registered in provider.go.
func NewWebhookConfigResource() resource.Resource { return &webhookConfigResource{} }

// webhookConfigResource manages /api/v1/webhooks/configs and, optionally,
// the config's notification templates.
type webhookConfigResource struct{ client *client.Client }

type webhookConfigModel struct {
	ID                    types.String `tfsdk:"id"`
	TypeID                types.Int64  `tfsdk:"type_id"`
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	URL                   types.String `tfsdk:"url"`
	HTTPMethod            types.String `tfsdk:"http_method"`
	AuthMethod            types.String `tfsdk:"auth_method"`
	AuthUsername          types.String `tfsdk:"auth_username"`
	AuthToken             types.String `tfsdk:"auth_token"`
	AuthPassword          types.String `tfsdk:"auth_password"`
	SecretKey             types.String `tfsdk:"secret_key"`
	Secret                types.String `tfsdk:"secret"`
	Headers               types.Map    `tfsdk:"headers"`
	MessageFormat         types.String `tfsdk:"message_format"`
	Timeout               types.Int64  `tfsdk:"timeout"`
	RetryCount            types.Int64  `tfsdk:"retry_count"`
	RetryDelay            types.Int64  `tfsdk:"retry_delay"`
	EnabledAlertTypes     types.Set    `tfsdk:"enabled_alert_types"`
	EnabledMonitorTypes   types.Set    `tfsdk:"enabled_monitor_types"`
	QuietHoursEnabled     types.Bool   `tfsdk:"quiet_hours_enabled"`
	QuietHoursStart       types.String `tfsdk:"quiet_hours_start"`
	QuietHoursEnd         types.String `tfsdk:"quiet_hours_end"`
	QuietHoursTimezone    types.String `tfsdk:"quiet_hours_timezone"`
	IsActive              types.Bool   `tfsdk:"is_active"`
	NotificationTemplates types.Map    `tfsdk:"notification_templates"`
	CreatedAt             types.String `tfsdk:"created_at"`
}

var clockRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

var templateAttrTypes = map[string]attr.Type{"content": types.StringType, "format": types.StringType}

func (r *webhookConfigResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_webhook_config"
}

func (r *webhookConfigResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keepStr := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	keepInt := []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}
	keepBool := []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}
	keepSet := []planmodifier.Set{setplanmodifier.UseStateForUnknown()}
	clock := []validator.String{stringvalidator.RegexMatches(clockRe, "must be HH:MM (00:00-23:59)")}
	nonEmpty := []validator.String{stringvalidator.LengthAtLeast(1)}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an outgoing webhook (`/api/v1/webhooks/configs`): where alerts are sent, how they are " +
			"authenticated and signed, which alerts and monitor types go out, quiet hours and per-alert notification templates. " +
			"Monitors send to it through `uptimewarden_monitor.selected_webhook_ids`. Requires the `webhooks:read` and " +
			"`webhooks:write` permissions.\n\n" +
			"Credentials (`auth_token`, `auth_password`, `secret_key`) are write-only on the API: UptimeWarden never returns " +
			"them, so the provider keeps the configured value in state and does not detect a change made elsewhere, " +
			"except that a credential removed elsewhere shows as a change.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Public ID of the webhook config (ULID).",
				Computed:            true, PlanModifiers: keepStr,
			},
			"type_id": schema.Int64Attribute{
				MarkdownDescription: "Webhook type id (the dashboard's webhook type list, e.g. `1` = Custom webhook, `2` = Slack). Changing it replaces the webhook.",
				Required:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
				Validators:          []validator.Int64{int64validator.AtLeast(1)},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name (1-100 characters).", Required: true,
				Validators: []validator.String{stringvalidator.LengthBetween(1, 100)},
			},
			"description": schema.StringAttribute{MarkdownDescription: "Description.", Optional: true, Validators: nonEmpty},
			"url": schema.StringAttribute{
				MarkdownDescription: "The http(s) address alerts are sent to. A plain `http://` address works and produces a warning.",
				Required:            true,
			},
			"http_method": schema.StringAttribute{
				MarkdownDescription: "`GET`, `POST`, `PUT`, `PATCH` or `DELETE`. Default `POST`.",
				Optional:            true, Computed: true, PlanModifiers: keepStr,
				Validators: []validator.String{stringvalidator.OneOf("GET", "POST", "PUT", "PATCH", "DELETE")},
			},
			"auth_method": schema.StringAttribute{
				MarkdownDescription: "`none`, `bearer` (sends `auth_token`), `basic` (`auth_username` + `auth_password`) or `custom` (`auth_token` holds a JSON object of headers).",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.OneOf("none", "bearer", "basic", "custom")},
			},
			"auth_username": schema.StringAttribute{MarkdownDescription: "Basic auth user name.", Optional: true, Validators: nonEmpty},
			"auth_token": schema.StringAttribute{
				MarkdownDescription: "Bearer token, or for `custom` a JSON object of headers. Write-only on the API.",
				Optional:            true, Sensitive: true,
			},
			"auth_password": schema.StringAttribute{
				MarkdownDescription: "Basic auth password. Write-only on the API.", Optional: true, Sensitive: true,
			},
			"secret_key": schema.StringAttribute{
				MarkdownDescription: "Your own signing secret. Leave it out and UptimeWarden generates one (see `secret`); " +
					"removing it later has UptimeWarden generate a new one. Write-only on the API.",
				Optional: true, Sensitive: true,
			},
			"secret": schema.StringAttribute{
				MarkdownDescription: "The signing secret every delivery is signed with: `secret_key` when set, otherwise the one " +
					"UptimeWarden generated (returned by the API once, on create or rotation; kept in state). Null after import.",
				Computed: true, Sensitive: true, PlanModifiers: keepStr,
			},
			"headers": schema.MapAttribute{
				MarkdownDescription: "Extra request headers.", ElementType: types.StringType, Optional: true,
			},
			"message_format": schema.StringAttribute{
				MarkdownDescription: "`json`, `markdown`, `html`, `plain` or `text`. Once set it cannot be removed (the API has no way to clear it), only changed.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.OneOf("json", "markdown", "html", "plain", "text")},
			},
			"timeout": schema.Int64Attribute{
				MarkdownDescription: "Request timeout in seconds (1-300). Default 30.",
				Optional:            true, Computed: true, PlanModifiers: keepInt,
				Validators: []validator.Int64{int64validator.Between(1, 300)},
			},
			"retry_count": schema.Int64Attribute{
				MarkdownDescription: "Retries after a failed delivery (0-10). Default 3.",
				Optional:            true, Computed: true, PlanModifiers: keepInt,
				Validators: []validator.Int64{int64validator.Between(0, 10)},
			},
			"retry_delay": schema.Int64Attribute{
				MarkdownDescription: "Seconds between retries (0-3600). Default 5.",
				Optional:            true, Computed: true, PlanModifiers: keepInt,
				Validators: []validator.Int64{int64validator.Between(0, 3600)},
			},
			"enabled_alert_types": schema.SetAttribute{
				MarkdownDescription: "Alert types sent (e.g. `down`, `recovery`, `ssl`). Empty = every alert type.",
				ElementType:         types.StringType, Optional: true, Computed: true, PlanModifiers: keepSet,
			},
			"enabled_monitor_types": schema.SetAttribute{
				MarkdownDescription: "Monitor types whose alerts are sent (e.g. `http`). Empty = every type.",
				ElementType:         types.StringType, Optional: true, Computed: true, PlanModifiers: keepSet,
			},
			"quiet_hours_enabled": schema.BoolAttribute{
				MarkdownDescription: "Hold alerts during quiet hours. Default false.",
				Optional:            true, Computed: true, PlanModifiers: keepBool,
			},
			"quiet_hours_start": schema.StringAttribute{MarkdownDescription: "Quiet hours start, `HH:MM`.", Optional: true, Validators: clock},
			"quiet_hours_end":   schema.StringAttribute{MarkdownDescription: "Quiet hours end, `HH:MM`.", Optional: true, Validators: clock},
			"quiet_hours_timezone": schema.StringAttribute{
				MarkdownDescription: "IANA time zone of the quiet hours, e.g. `Europe/Istanbul`. Default `UTC`.",
				Optional:            true, Computed: true, PlanModifiers: keepStr,
			},
			"is_active": schema.BoolAttribute{
				MarkdownDescription: "Whether alerts are sent. Default true.",
				Optional:            true, Computed: true, PlanModifiers: keepBool,
			},
			"notification_templates": schema.MapNestedAttribute{
				MarkdownDescription: "Message templates keyed by alert type (`down`, `recovery`, `ssl`, …). When set, it is " +
					"the whole list: templates for other alert types are removed. Leave it out to leave templates alone.",
				Optional: true,
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"content": schema.StringAttribute{MarkdownDescription: "Template body.", Required: true},
					"format": schema.StringAttribute{
						MarkdownDescription: "`json`, `markdown`, `html` or `plain`. Default `json`.",
						Optional:            true, Computed: true, Default: stringdefault.StaticString("json"),
						Validators: []validator.String{stringvalidator.OneOf("json", "markdown", "html", "plain")},
					},
				}},
			},
			"created_at": schema.StringAttribute{MarkdownDescription: "Creation time.", Computed: true, PlanModifiers: keepStr},
		},
	}
}

func (r *webhookConfigResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c := configureClient(req, resp); c != nil {
		r.client = c
	}
}

// ModifyPlan derives `secret` and refuses removing message_format.
func (r *webhookConfigResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan webhookConfigModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var prior *webhookConfigModel
	if !req.State.Raw.IsNull() {
		prior = &webhookConfigModel{}
		resp.Diagnostics.Append(req.State.Get(ctx, prior)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	switch {
	case plan.SecretKey.IsUnknown():
		plan.Secret = types.StringUnknown()
	case !plan.SecretKey.IsNull():
		plan.Secret = plan.SecretKey
	case prior == nil || !prior.SecretKey.IsNull():
		// New webhook, or secret_key removed: UptimeWarden generates one.
		plan.Secret = types.StringUnknown()
	}
	if prior != nil && plan.MessageFormat.IsNull() && !prior.MessageFormat.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("message_format"), "message_format cannot be removed",
			"The UptimeWarden API cannot clear a webhook's message format once set; set it to another value instead "+
				"(current: "+prior.MessageFormat.ValueString()+").")
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func webhookCreateBody(ctx context.Context, m *webhookConfigModel) (map[string]any, diag.Diagnostics) {
	var diags diag.Diagnostics
	b := map[string]any{"typeId": m.TypeID.ValueInt64(), "name": m.Name.ValueString(), "url": m.URL.ValueString()}
	putStr := func(k string, v types.String) {
		if isSet(v) {
			b[k] = v.ValueString()
		}
	}
	putStr("description", m.Description)
	putStr("httpMethod", m.HTTPMethod)
	putStr("authMethod", m.AuthMethod)
	putStr("authUsername", m.AuthUsername)
	putStr("authToken", m.AuthToken)
	putStr("authPassword", m.AuthPassword)
	putStr("secretKey", m.SecretKey)
	putStr("messageFormat", m.MessageFormat)
	putStr("quietHoursStart", m.QuietHoursStart)
	putStr("quietHoursEnd", m.QuietHoursEnd)
	putStr("quietHoursTimezone", m.QuietHoursTimezone)
	for k, v := range map[string]types.Int64{"timeout": m.Timeout, "retryCount": m.RetryCount, "retryDelay": m.RetryDelay} {
		if isSet(v) {
			b[k] = v.ValueInt64()
		}
	}
	if isSet(m.QuietHoursEnabled) {
		b["quietHoursEnabled"] = m.QuietHoursEnabled.ValueBool()
	}
	if isSet(m.IsActive) {
		b["isActive"] = m.IsActive.ValueBool()
	}
	if isSet(m.Headers) {
		h := map[string]string{}
		diags.Append(m.Headers.ElementsAs(ctx, &h, false)...)
		b["headers"] = h
	}
	if isSet(m.EnabledAlertTypes) {
		v, d := setStrings(ctx, m.EnabledAlertTypes)
		diags.Append(d...)
		b["enabledAlertTypes"] = v
	}
	if isSet(m.EnabledMonitorTypes) {
		v, d := setStrings(ctx, m.EnabledMonitorTypes)
		diags.Append(d...)
		b["enabledMonitorTypes"] = v
	}
	return b, diags
}

// webhookUpdateBody holds the fields that differ between plan and prior.
func webhookUpdateBody(ctx context.Context, plan, prior *webhookConfigModel) (map[string]any, diag.Diagnostics) {
	var diags diag.Diagnostics
	b := map[string]any{}
	str := func(k string, p, s types.String) {
		if !p.IsUnknown() && !p.Equal(s) {
			b[k] = clearable(p)
		}
	}
	str("name", plan.Name, prior.Name)
	str("url", plan.URL, prior.URL)
	str("description", plan.Description, prior.Description)
	str("authMethod", plan.AuthMethod, prior.AuthMethod)
	str("authUsername", plan.AuthUsername, prior.AuthUsername)
	str("authToken", plan.AuthToken, prior.AuthToken)
	str("authPassword", plan.AuthPassword, prior.AuthPassword)
	str("quietHoursStart", plan.QuietHoursStart, prior.QuietHoursStart)
	str("quietHoursEnd", plan.QuietHoursEnd, prior.QuietHoursEnd)
	if isSet(plan.HTTPMethod) && !plan.HTTPMethod.Equal(prior.HTTPMethod) {
		b["httpMethod"] = plan.HTTPMethod.ValueString()
	}
	if isSet(plan.MessageFormat) && !plan.MessageFormat.Equal(prior.MessageFormat) {
		b["messageFormat"] = plan.MessageFormat.ValueString()
	}
	if isSet(plan.QuietHoursTimezone) && !plan.QuietHoursTimezone.Equal(prior.QuietHoursTimezone) {
		b["quietHoursTimezone"] = plan.QuietHoursTimezone.ValueString()
	}
	if !plan.SecretKey.Equal(prior.SecretKey) && !plan.SecretKey.IsUnknown() {
		if plan.SecretKey.IsNull() {
			b["rotateSecret"] = true
		} else {
			b["secretKey"] = plan.SecretKey.ValueString()
		}
	}
	for k, pair := range map[string][2]types.Int64{
		"timeout": {plan.Timeout, prior.Timeout}, "retryCount": {plan.RetryCount, prior.RetryCount}, "retryDelay": {plan.RetryDelay, prior.RetryDelay},
	} {
		if isSet(pair[0]) && !pair[0].Equal(pair[1]) {
			b[k] = pair[0].ValueInt64()
		}
	}
	if isSet(plan.QuietHoursEnabled) && !plan.QuietHoursEnabled.Equal(prior.QuietHoursEnabled) {
		b["quietHoursEnabled"] = plan.QuietHoursEnabled.ValueBool()
	}
	if isSet(plan.IsActive) && !plan.IsActive.Equal(prior.IsActive) {
		b["isActive"] = plan.IsActive.ValueBool()
	}
	if !plan.Headers.IsUnknown() && !plan.Headers.Equal(prior.Headers) {
		h := map[string]string{}
		if !plan.Headers.IsNull() {
			diags.Append(plan.Headers.ElementsAs(ctx, &h, false)...)
		}
		b["headers"] = h
	}
	if isSet(plan.EnabledAlertTypes) && !plan.EnabledAlertTypes.Equal(prior.EnabledAlertTypes) {
		v, d := setStrings(ctx, plan.EnabledAlertTypes)
		diags.Append(d...)
		b["enabledAlertTypes"] = v
	}
	if isSet(plan.EnabledMonitorTypes) && !plan.EnabledMonitorTypes.Equal(prior.EnabledMonitorTypes) {
		v, d := setStrings(ctx, plan.EnabledMonitorTypes)
		diags.Append(d...)
		b["enabledMonitorTypes"] = v
	}
	return b, diags
}

// webhookToState writes the API row into m. Write-only credentials keep the
// value in m (the configured one) unless the API says none is stored.
func webhookToState(w *client.WebhookConfig, m *webhookConfigModel) diag.Diagnostics {
	var diags diag.Diagnostics
	m.ID = types.StringValue(w.PublicID)
	m.TypeID = types.Int64Value(w.TypeID)
	m.Name = types.StringValue(w.Name)
	m.Description = apiString(w.Description)
	m.URL = types.StringValue(w.URL)
	m.HTTPMethod = types.StringValue(w.HTTPMethod)
	m.AuthMethod = apiString(w.AuthMethod)
	m.AuthUsername = apiString(w.AuthUsername)
	if !w.HasAuthToken || m.AuthToken.IsUnknown() {
		m.AuthToken = types.StringNull()
	}
	if !w.HasAuthPassword || m.AuthPassword.IsUnknown() {
		m.AuthPassword = types.StringNull()
	}
	if !w.HasSecretKey || m.SecretKey.IsUnknown() {
		m.SecretKey = types.StringNull()
	}
	switch {
	case w.Secret != "":
		m.Secret = types.StringValue(w.Secret)
	case !m.SecretKey.IsNull():
		m.Secret = m.SecretKey
	case !w.HasSecretKey || m.Secret.IsUnknown():
		m.Secret = types.StringNull()
	}

	headers := map[string]attr.Value{}
	if len(w.Headers) > 0 && string(w.Headers) != "null" {
		var raw map[string]any
		if err := json.Unmarshal(w.Headers, &raw); err != nil {
			diags.AddError("Unexpected webhook headers", fmt.Sprintf("headers is not a JSON object: %s", w.Headers))
		}
		for k, v := range raw {
			if s, ok := v.(string); ok {
				headers[k] = types.StringValue(s)
			} else {
				b, _ := json.Marshal(v)
				headers[k] = types.StringValue(string(b))
			}
		}
	}
	if len(headers) == 0 && (m.Headers.IsNull() || m.Headers.IsUnknown()) {
		m.Headers = types.MapNull(types.StringType)
	} else {
		m.Headers = types.MapValueMust(types.StringType, headers)
	}

	m.MessageFormat = apiString(w.MessageFormat)
	m.Timeout = types.Int64Value(w.Timeout)
	m.RetryCount = types.Int64Value(w.RetryCount)
	m.RetryDelay = types.Int64Value(w.RetryDelay)
	m.EnabledAlertTypes = stringSet(w.EnabledAlertTypes)
	m.EnabledMonitorTypes = stringSet(w.EnabledMonitorTypes)
	m.QuietHoursEnabled = types.BoolValue(w.QuietHoursEnabled)
	m.QuietHoursStart = apiString(w.QuietHoursStart)
	m.QuietHoursEnd = apiString(w.QuietHoursEnd)
	m.QuietHoursTimezone = types.StringValue(w.QuietHoursTimezone)
	m.IsActive = types.BoolValue(w.IsActive)
	m.CreatedAt = types.StringValue(w.CreatedAt)
	return diags
}

type templateModel struct {
	Content types.String `tfsdk:"content"`
	Format  types.String `tfsdk:"format"`
}

// readTemplates fills m.NotificationTemplates from the API when the
// attribute is managed (non-null in m).
func (r *webhookConfigResource) readTemplates(ctx context.Context, m *webhookConfigModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if m.NotificationTemplates.IsNull() {
		return diags
	}
	list, err := r.client.ListWebhookTemplates(ctx, m.ID.ValueString())
	if err != nil {
		diags.AddError("Error reading webhook notification templates", err.Error())
		return diags
	}
	vals := map[string]attr.Value{}
	for _, t := range list {
		format := t.Format
		if format == "" {
			format = "json"
		}
		vals[t.AlarmType] = types.ObjectValueMust(templateAttrTypes, map[string]attr.Value{
			"content": types.StringValue(t.TemplateContent), "format": types.StringValue(format),
		})
	}
	m.NotificationTemplates = types.MapValueMust(types.ObjectType{AttrTypes: templateAttrTypes}, vals)
	return diags
}

// syncTemplates makes the config's templates match desired (when managed).
func (r *webhookConfigResource) syncTemplates(ctx context.Context, id string, desired types.Map) diag.Diagnostics {
	var diags diag.Diagnostics
	if desired.IsNull() || desired.IsUnknown() {
		return diags
	}
	want := map[string]templateModel{}
	diags.Append(desired.ElementsAs(ctx, &want, false)...)
	if diags.HasError() {
		return diags
	}
	have, err := r.client.ListWebhookTemplates(ctx, id)
	if err != nil {
		diags.AddError("Error reading webhook notification templates", err.Error())
		return diags
	}
	current := map[string]client.WebhookTemplate{}
	for _, t := range have {
		current[t.AlarmType] = t
	}
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		w := want[k]
		if c, ok := current[k]; ok && c.TemplateContent == w.Content.ValueString() && c.Format == w.Format.ValueString() {
			continue
		}
		if err := r.client.PutWebhookTemplate(ctx, id, k, w.Content.ValueString(), w.Format.ValueString()); err != nil {
			diags.AddAttributeError(path.Root("notification_templates").AtMapKey(k), "Error saving notification template", err.Error())
		}
	}
	for k := range current {
		if _, ok := want[k]; ok {
			continue
		}
		if err := r.client.DeleteWebhookTemplate(ctx, id, k); err != nil && !client.IsNotFoundErr(err) {
			diags.AddAttributeError(path.Root("notification_templates").AtMapKey(k), "Error removing notification template", err.Error())
		}
	}
	return diags
}

func (r *webhookConfigResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan webhookConfigModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, diags := webhookCreateBody(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	w, err := r.client.CreateWebhookConfig(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Error creating webhook config", err.Error())
		return
	}
	addWarnings(&resp.Diagnostics, "UptimeWarden webhook warning", w.Warnings)
	state := plan
	resp.Diagnostics.Append(webhookToState(w, &state)...)

	// The create route treats 0 as "use the default" for timeout, retryCount
	// and retryDelay, so a configured 0 is set with a follow-up PATCH.
	followUp := map[string]any{}
	for k, pair := range map[string][2]types.Int64{
		"timeout": {plan.Timeout, state.Timeout}, "retryCount": {plan.RetryCount, state.RetryCount}, "retryDelay": {plan.RetryDelay, state.RetryDelay},
	} {
		if isSet(pair[0]) && !pair[0].Equal(pair[1]) {
			followUp[k] = pair[0].ValueInt64()
		}
	}
	if len(followUp) > 0 {
		u, uErr := r.client.UpdateWebhookConfig(ctx, w.PublicID, followUp)
		if uErr != nil {
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			resp.Diagnostics.AddError("Error finishing webhook config creation",
				fmt.Sprintf("The webhook was created (id %s) but the follow-up update failed: %s", w.PublicID, uErr))
			return
		}
		resp.Diagnostics.Append(webhookToState(u, &state)...)
	}

	resp.Diagnostics.Append(r.syncTemplates(ctx, w.PublicID, plan.NotificationTemplates)...)
	resp.Diagnostics.Append(r.readTemplates(ctx, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *webhookConfigResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state webhookConfigModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	w, err := r.client.GetWebhookConfig(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFoundErr(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading webhook config", err.Error())
		return
	}
	resp.Diagnostics.Append(webhookToState(w, &state)...)
	resp.Diagnostics.Append(r.readTemplates(ctx, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *webhookConfigResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, prior webhookConfigModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := prior.ID.ValueString()
	body, diags := webhookUpdateBody(ctx, &plan, &prior)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	var w *client.WebhookConfig
	var err error
	if len(body) == 0 {
		w, err = r.client.GetWebhookConfig(ctx, id)
	} else {
		w, err = r.client.UpdateWebhookConfig(ctx, id, body)
	}
	if err != nil {
		resp.Diagnostics.AddError("Error updating webhook config", err.Error())
		return
	}
	if len(body) > 0 {
		addWarnings(&resp.Diagnostics, "UptimeWarden webhook warning", w.Warnings)
	}
	state := plan
	resp.Diagnostics.Append(webhookToState(w, &state)...)
	resp.Diagnostics.Append(r.syncTemplates(ctx, id, plan.NotificationTemplates)...)
	resp.Diagnostics.Append(r.readTemplates(ctx, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *webhookConfigResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state webhookConfigModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteWebhookConfig(ctx, state.ID.ValueString()); err != nil && !client.IsNotFoundErr(err) {
		resp.Diagnostics.AddError("Error deleting webhook config", err.Error())
	}
}

// ImportState supports `terraform import uptimewarden_webhook_config.x <publicId>`.
// Credentials and `secret` import as null; notification_templates is
// imported when the config has any.
func (r *webhookConfigResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	w, err := r.client.GetWebhookConfig(ctx, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error importing webhook config", err.Error())
		return
	}
	state := webhookConfigModel{
		AuthToken: types.StringNull(), AuthPassword: types.StringNull(), SecretKey: types.StringNull(), Secret: types.StringNull(),
		Headers: types.MapNull(types.StringType), NotificationTemplates: types.MapNull(types.ObjectType{AttrTypes: templateAttrTypes}),
	}
	resp.Diagnostics.Append(webhookToState(w, &state)...)
	if tpls, err := r.client.ListWebhookTemplates(ctx, req.ID); err == nil && len(tpls) > 0 {
		state.NotificationTemplates = types.MapValueMust(types.ObjectType{AttrTypes: templateAttrTypes}, map[string]attr.Value{})
		resp.Diagnostics.Append(r.readTemplates(ctx, &state)...)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
