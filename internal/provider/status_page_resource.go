package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uptimewarden/terraform-provider-uptimewarden/internal/client"
)

var _ resource.Resource = &statusPageResource{}
var _ resource.ResourceWithImportState = &statusPageResource{}
var _ resource.ResourceWithModifyPlan = &statusPageResource{}

// NewStatusPageResource is registered in provider.go.
func NewStatusPageResource() resource.Resource { return &statusPageResource{} }

// statusPageResource manages /api/v1/status-pages and the page's monitors.
type statusPageResource struct{ client *client.Client }

type statusPageModel struct {
	ID                       types.String `tfsdk:"id"`
	Name                     types.String `tfsdk:"name"`
	Title                    types.String `tfsdk:"title"`
	Slug                     types.String `tfsdk:"slug"`
	Description              types.String `tfsdk:"description"`
	Domain                   types.String `tfsdk:"domain"`
	LogoURL                  types.String `tfsdk:"logo_url"`
	FaviconURL               types.String `tfsdk:"favicon_url"`
	CustomHTML               types.String `tfsdk:"custom_html"`
	IsPublic                 types.Bool   `tfsdk:"is_public"`
	Password                 types.String `tfsdk:"password"`
	PasswordProtected        types.Bool   `tfsdk:"password_protected"`
	Theme                    types.String `tfsdk:"theme"`
	CustomMetaTags           types.String `tfsdk:"custom_meta_tags"`
	AllowSubscriptions       types.Bool   `tfsdk:"allow_subscriptions"`
	ShowHistory              types.Bool   `tfsdk:"show_history"`
	HistoryDays              types.Int64  `tfsdk:"history_days"`
	ShowResponseTime         types.Bool   `tfsdk:"show_response_time"`
	ShowUptime               types.Bool   `tfsdk:"show_uptime"`
	HidePoweredBy            types.Bool   `tfsdk:"hide_powered_by"`
	AutoIncidents            types.String `tfsdk:"auto_incidents"`
	AutoIncidentMinMinutes   types.Int64  `tfsdk:"auto_incident_min_minutes"`
	Monitors                 types.Set    `tfsdk:"monitors"`
	DomainVerificationStatus types.String `tfsdk:"domain_verification_status"`
	CreatedAt                types.String `tfsdk:"created_at"`
}

// statusPageUnclearable are the optional strings the API cannot clear: a
// PATCH with "" leaves them unchanged.
var statusPageUnclearable = []struct{ tf, api string }{
	{"description", "description"}, {"logo_url", "logoUrl"}, {"favicon_url", "faviconUrl"}, {"custom_html", "customHtml"},
}

func (r *statusPageResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_status_page"
}

func (r *statusPageResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keepStr := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	keepBool := []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}
	keepInt := []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}
	nonEmpty := []validator.String{stringvalidator.LengthAtLeast(1)}
	optBool := func(desc string) schema.BoolAttribute {
		return schema.BoolAttribute{MarkdownDescription: desc, Optional: true, Computed: true, PlanModifiers: keepBool}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a public status page (`/api/v1/status-pages`) and which monitors it shows. " +
			"Requires the `status_pages:read` and `status_pages:write` permissions. Plan limits (number of pages, " +
			"custom domains, removing the \"Powered by\" badge) are the dashboard's.",
		Attributes: map[string]schema.Attribute{
			"id":    schema.StringAttribute{MarkdownDescription: "Public ID of the status page (ULID).", Computed: true, PlanModifiers: keepStr},
			"name":  schema.StringAttribute{MarkdownDescription: "Name (shown in the dashboard).", Required: true, Validators: nonEmpty},
			"title": schema.StringAttribute{MarkdownDescription: "Title shown on the page.", Required: true, Validators: nonEmpty},
			"slug": schema.StringAttribute{
				MarkdownDescription: "URL slug. Default: derived from `name`.",
				Optional:            true, Computed: true, PlanModifiers: keepStr, Validators: nonEmpty,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Description. Once set it can be changed but not removed (the API cannot clear it).",
				Optional:            true, Validators: nonEmpty,
			},
			"domain": schema.StringAttribute{MarkdownDescription: "Custom domain, e.g. `status.acme.com` (paid plans).", Optional: true, Validators: nonEmpty},
			"logo_url": schema.StringAttribute{
				MarkdownDescription: "Logo URL. Once set it can be changed but not removed.", Optional: true, Validators: nonEmpty,
			},
			"favicon_url": schema.StringAttribute{
				MarkdownDescription: "Favicon URL. Once set it can be changed but not removed.", Optional: true, Validators: nonEmpty,
			},
			"custom_html": schema.StringAttribute{
				MarkdownDescription: "Custom HTML. Once set it can be changed but not removed.", Optional: true, Validators: nonEmpty,
			},
			"is_public": optBool("Whether the page is published. Default true."),
			"password": schema.StringAttribute{
				MarkdownDescription: "Password that protects the page. Write-only on the API: the provider keeps the configured value; removing it removes the protection.",
				Optional:            true, Sensitive: true, Validators: nonEmpty,
			},
			"password_protected": schema.BoolAttribute{MarkdownDescription: "Whether the page has a password.", Computed: true},
			"theme": schema.StringAttribute{
				MarkdownDescription: "Theme as JSON, e.g. `jsonencode({ primaryColor = \"#E5A524\", darkMode = true })`. Replaces the whole theme. Default: UptimeWarden's theme.",
				Optional:            true, Computed: true, PlanModifiers: keepStr,
			},
			"custom_meta_tags": schema.StringAttribute{
				MarkdownDescription: "Custom meta tags as JSON.", Optional: true, Computed: true, PlanModifiers: keepStr,
			},
			"allow_subscriptions": optBool("Visitors may subscribe to updates. Default true."),
			"show_history":        optBool("Show uptime history. Default true."),
			"history_days": schema.Int64Attribute{
				MarkdownDescription: "Days of history shown. Default 30.",
				Optional:            true, Computed: true, PlanModifiers: keepInt,
				Validators: []validator.Int64{int64validator.AtLeast(1)},
			},
			"show_response_time": optBool("Show response times. Default true."),
			"show_uptime":        optBool("Show uptime percentages. Default true."),
			"hide_powered_by":    optBool("Hide the \"Powered by UptimeWarden\" badge (plans with white label). Default false."),
			"auto_incidents": schema.StringAttribute{
				MarkdownDescription: "Which monitor incidents appear on the page by themselves: `off`, `outages` or `all`. Default `outages`.",
				Optional:            true, Computed: true, PlanModifiers: keepStr,
				Validators: []validator.String{stringvalidator.OneOf("off", "outages", "all")},
			},
			"auto_incident_min_minutes": schema.Int64Attribute{
				MarkdownDescription: "Minutes an incident must last before it appears (0-1440). Default 5.",
				Optional:            true, Computed: true, PlanModifiers: keepInt,
				Validators: []validator.Int64{int64validator.Between(0, 1440)},
			},
			"monitors": schema.SetAttribute{
				MarkdownDescription: "Public IDs of the monitors shown on the page. Leave it out to manage the page's monitors elsewhere.",
				ElementType:         types.StringType, Optional: true,
			},
			"domain_verification_status": schema.StringAttribute{
				MarkdownDescription: "Custom domain verification status (`unconfigured`, `pending`, `verified`, …).",
				Computed:            true,
			},
			"created_at": schema.StringAttribute{MarkdownDescription: "Creation time.", Computed: true, PlanModifiers: keepStr},
		},
	}
}

func (r *statusPageResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c := configureClient(req, resp); c != nil {
		r.client = c
	}
}

// ModifyPlan refuses, at plan time, removing a field the API cannot clear.
func (r *statusPageResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var pw types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("password"), &pw)...)
	if req.State.Raw.IsNull() {
		if !pw.IsUnknown() {
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("password_protected"), !pw.IsNull())...)
		}
		return
	}
	// The verification status changes only with the domain.
	var domain, priorDomain, status types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("domain"), &domain)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("domain"), &priorDomain)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("domain_verification_status"), &status)...)
	if domain.Equal(priorDomain) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("domain_verification_status"), status)...)
	}
	for _, f := range statusPageUnclearable {
		var planned, prior types.String
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(f.tf), &planned)...)
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(f.tf), &prior)...)
		if planned.IsNull() && !prior.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root(f.tf), f.tf+" cannot be removed",
				"The UptimeWarden API cannot clear a status page's "+f.tf+" once set; change it instead.")
		}
	}
	// password_protected follows password; a password set elsewhere (not in
	// state) stays as it is.
	var priorPw types.String
	var priorProtected types.Bool
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("password"), &priorPw)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("password_protected"), &priorProtected)...)
	switch {
	case pw.IsUnknown():
	case !pw.IsNull():
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("password_protected"), true)...)
	case !priorPw.IsNull():
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("password_protected"), false)...)
	default:
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("password_protected"), priorProtected)...)
	}
}

func jsonAttr(v types.String, attr string, d *diag.Diagnostics) (json.RawMessage, bool) {
	if !isSet(v) {
		return nil, false
	}
	if !json.Valid([]byte(v.ValueString())) {
		d.AddAttributeError(path.Root(attr), "Invalid JSON", attr+" must be JSON (use jsonencode).")
		return nil, false
	}
	return json.RawMessage(v.ValueString()), true
}

func statusPageBody(plan, prior *statusPageModel) (map[string]any, diag.Diagnostics) {
	var d diag.Diagnostics
	b := map[string]any{}
	creating := prior == nil
	str := func(k string, p types.String, s types.String) {
		if p.IsUnknown() {
			return
		}
		if creating {
			if !p.IsNull() {
				b[k] = p.ValueString()
			}
			return
		}
		if !p.Equal(s) {
			b[k] = clearable(p)
		}
	}
	boolean := func(k string, p, s types.Bool) {
		if isSet(p) && (creating || !p.Equal(s)) {
			b[k] = p.ValueBool()
		}
	}
	integer := func(k string, p, s types.Int64) {
		if isSet(p) && (creating || !p.Equal(s)) {
			b[k] = p.ValueInt64()
		}
	}
	if prior == nil {
		prior = &statusPageModel{}
	}
	str("name", plan.Name, prior.Name)
	str("title", plan.Title, prior.Title)
	if isSet(plan.Slug) && (creating || !plan.Slug.Equal(prior.Slug)) {
		b["slug"] = plan.Slug.ValueString()
	}
	str("description", plan.Description, prior.Description)
	str("domain", plan.Domain, prior.Domain)
	str("logoUrl", plan.LogoURL, prior.LogoURL)
	str("faviconUrl", plan.FaviconURL, prior.FaviconURL)
	str("customHtml", plan.CustomHTML, prior.CustomHTML)
	if !plan.Password.IsUnknown() && (creating || !plan.Password.Equal(prior.Password)) {
		if plan.Password.IsNull() {
			if !creating {
				b["password"] = nil
			}
		} else {
			b["password"] = plan.Password.ValueString()
		}
	}
	if isSet(plan.AutoIncidents) && (creating || !plan.AutoIncidents.Equal(prior.AutoIncidents)) {
		b["autoIncidents"] = plan.AutoIncidents.ValueString()
	}
	boolean("isPublic", plan.IsPublic, prior.IsPublic)
	boolean("allowSubscriptions", plan.AllowSubscriptions, prior.AllowSubscriptions)
	boolean("showHistory", plan.ShowHistory, prior.ShowHistory)
	boolean("showResponseTime", plan.ShowResponseTime, prior.ShowResponseTime)
	boolean("showUptime", plan.ShowUptime, prior.ShowUptime)
	boolean("hidePoweredBy", plan.HidePoweredBy, prior.HidePoweredBy)
	integer("historyDays", plan.HistoryDays, prior.HistoryDays)
	integer("autoIncidentMinMinutes", plan.AutoIncidentMinMinutes, prior.AutoIncidentMinMinutes)
	if creating || !plan.Theme.Equal(prior.Theme) {
		if v, ok := jsonAttr(plan.Theme, "theme", &d); ok {
			b["theme"] = v
		}
	}
	if creating || !plan.CustomMetaTags.Equal(prior.CustomMetaTags) {
		if v, ok := jsonAttr(plan.CustomMetaTags, "custom_meta_tags", &d); ok {
			b["customMetaTags"] = v
		}
	}
	return b, d
}

func statusPageToState(p *client.StatusPage, m *statusPageModel) {
	m.ID = types.StringValue(p.PublicID)
	m.Name = types.StringValue(p.Name)
	m.Title = types.StringValue(p.Title)
	m.Slug = types.StringValue(p.Slug)
	m.Description = apiString(p.Description)
	m.Domain = apiString(p.Domain)
	m.LogoURL = apiString(p.LogoURL)
	m.FaviconURL = apiString(p.FaviconURL)
	m.CustomHTML = apiString(p.CustomHTML)
	m.IsPublic = types.BoolValue(p.IsPublic)
	m.PasswordProtected = types.BoolValue(p.PasswordProtected)
	if !p.PasswordProtected || m.Password.IsUnknown() {
		m.Password = types.StringNull()
	}
	m.Theme = jsonState(p.Theme, m.Theme)
	m.CustomMetaTags = jsonState(p.CustomMetaTags, m.CustomMetaTags)
	m.AllowSubscriptions = types.BoolValue(p.AllowSubscriptions)
	m.ShowHistory = types.BoolValue(p.ShowHistory)
	m.HistoryDays = types.Int64Value(p.HistoryDays)
	m.ShowResponseTime = types.BoolValue(p.ShowResponseTime)
	m.ShowUptime = types.BoolValue(p.ShowUptime)
	m.HidePoweredBy = types.BoolValue(p.HidePoweredBy)
	m.AutoIncidents = types.StringValue(p.AutoIncidents)
	m.AutoIncidentMinMinutes = types.Int64Value(p.AutoIncidentMinMinutes)
	m.DomainVerificationStatus = types.StringValue(p.DomainVerificationStatus)
	m.CreatedAt = types.StringValue(p.CreatedAt)
}

// readMonitors fills m.Monitors from the API when the attribute is managed.
func (r *statusPageResource) readMonitors(ctx context.Context, m *statusPageModel, force bool) diag.Diagnostics {
	var d diag.Diagnostics
	if m.Monitors.IsNull() && !force {
		return d
	}
	list, err := r.client.ListStatusPageMonitors(ctx, m.ID.ValueString())
	if err != nil {
		d.AddError("Error reading status page monitors", err.Error())
		return d
	}
	ids := make([]string, 0, len(list))
	for _, x := range list {
		ids = append(ids, x.MonitorPublicID)
	}
	m.Monitors = stringSet(ids)
	return d
}

// syncMonitors adds and removes monitors so the page shows exactly desired.
func (r *statusPageResource) syncMonitors(ctx context.Context, id string, desired types.Set) diag.Diagnostics {
	var d diag.Diagnostics
	if desired.IsNull() || desired.IsUnknown() {
		return d
	}
	want, dd := setStrings(ctx, desired)
	d.Append(dd...)
	have, err := r.client.ListStatusPageMonitors(ctx, id)
	if err != nil {
		d.AddError("Error reading status page monitors", err.Error())
		return d
	}
	current := map[string]bool{}
	for _, x := range have {
		current[x.MonitorPublicID] = true
	}
	wanted := map[string]bool{}
	for _, mid := range want {
		wanted[mid] = true
		if current[mid] {
			continue
		}
		if err := r.client.AddStatusPageMonitor(ctx, id, mid); err != nil {
			d.AddAttributeError(path.Root("monitors"), "Error adding monitor "+mid+" to the status page", err.Error())
		}
	}
	for _, x := range have {
		if wanted[x.MonitorPublicID] {
			continue
		}
		if err := r.client.RemoveStatusPageMonitor(ctx, id, x.MonitorPublicID); err != nil && !client.IsNotFoundErr(err) {
			d.AddAttributeError(path.Root("monitors"), "Error removing monitor "+x.MonitorPublicID+" from the status page", err.Error())
		}
	}
	return d
}

func (r *statusPageResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan statusPageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, d := statusPageBody(&plan, nil)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.CreateStatusPage(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Error creating status page", err.Error())
		return
	}
	state := plan
	statusPageToState(p, &state)
	if dd := r.syncMonitors(ctx, p.PublicID, plan.Monitors); dd.HasError() {
		resp.Diagnostics.Append(dd...)
		resp.Diagnostics.Append(r.readMonitors(ctx, &state, false)...)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	resp.Diagnostics.Append(r.readMonitors(ctx, &state, false)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *statusPageResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state statusPageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.GetStatusPage(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFoundErr(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading status page", err.Error())
		return
	}
	statusPageToState(p, &state)
	resp.Diagnostics.Append(r.readMonitors(ctx, &state, false)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *statusPageResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, prior statusPageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := prior.ID.ValueString()
	body, d := statusPageBody(&plan, &prior)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	var p *client.StatusPage
	var err error
	if len(body) == 0 {
		p, err = r.client.GetStatusPage(ctx, id)
	} else {
		p, err = r.client.UpdateStatusPage(ctx, id, body)
	}
	if err != nil {
		resp.Diagnostics.AddError("Error updating status page", err.Error())
		return
	}
	state := plan
	statusPageToState(p, &state)
	resp.Diagnostics.Append(r.syncMonitors(ctx, id, plan.Monitors)...)
	resp.Diagnostics.Append(r.readMonitors(ctx, &state, false)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *statusPageResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state statusPageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteStatusPage(ctx, state.ID.ValueString()); err != nil && !client.IsNotFoundErr(err) {
		resp.Diagnostics.AddError("Error deleting status page", err.Error())
	}
}

// ImportState supports `terraform import uptimewarden_status_page.x <publicId>`.
// `password` imports as null (the API never returns it).
func (r *statusPageResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	p, err := r.client.GetStatusPage(ctx, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error importing status page", err.Error())
		return
	}
	state := statusPageModel{Password: types.StringNull(), Theme: types.StringNull(), CustomMetaTags: types.StringNull()}
	statusPageToState(p, &state)
	resp.Diagnostics.Append(r.readMonitors(ctx, &state, true)...)
	if p.PasswordProtected {
		resp.Diagnostics.AddWarning("Status page password not imported",
			fmt.Sprintf("Status page %s has a password; the API never returns it. Set `password` in the configuration to keep it.", req.ID))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
