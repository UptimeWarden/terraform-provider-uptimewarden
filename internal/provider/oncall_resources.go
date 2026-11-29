package provider

// uptimewarden_escalation_policy and uptimewarden_on_call_schedule over
// /api/v1/on-call. Both are replaced whole by PUT (which answers 204) and
// have no single GET, so a read finds the row in the list.

import (
	"context"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uptimewarden/terraform-provider-uptimewarden/internal/client"
)

// ---------------------------------------------------------------------------
// uptimewarden_escalation_policy
// ---------------------------------------------------------------------------

var _ resource.Resource = &escalationPolicyResource{}
var _ resource.ResourceWithImportState = &escalationPolicyResource{}

// NewEscalationPolicyResource is registered in provider.go.
func NewEscalationPolicyResource() resource.Resource { return &escalationPolicyResource{} }

type escalationPolicyResource struct{ client *client.Client }

type policyResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	RepeatCount types.Int64  `tfsdk:"repeat_count"`
	Steps       []stepModel  `tfsdk:"steps"`
}

type stepModel struct {
	TargetType    types.String `tfsdk:"target_type"`
	TargetID      types.String `tfsdk:"target_id"`
	WaitMinutes   types.Int64  `tfsdk:"wait_minutes"`
	Channels      types.Set    `tfsdk:"channels"`
	ChannelMinSev types.Map    `tfsdk:"channel_min_severity"`
}

var defaultStepChannels = []string{"email", "push", "sms"}

func (r *escalationPolicyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_escalation_policy"
}

func (r *escalationPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an escalation policy (`/api/v1/on-call/policies`): who is paged, in which order and on " +
			"which channels while an incident is not acknowledged. Monitors use it through " +
			"`uptimewarden_monitor.escalation_policy_id`. Requires the `on_call:read` and `on_call:write` permissions " +
			"and a plan with escalation policies.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Public ID of the policy (ULID).",
				Computed:            true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name (1-255 characters).", Required: true,
				Validators: []validator.String{stringvalidator.LengthBetween(1, 255)},
			},
			"repeat_count": schema.Int64Attribute{
				MarkdownDescription: "Times the policy starts again from the first step after the last one while nobody acknowledges (0-3). Default 0.",
				Optional:            true, Computed: true, Default: int64default.StaticInt64(0),
				Validators: []validator.Int64{int64validator.Between(0, 3)},
			},
			"steps": schema.ListNestedAttribute{
				MarkdownDescription: "Steps in the order they run (1-10).",
				Required:            true,
				Validators:          []validator.List{listvalidator.SizeBetween(1, 10)},
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"target_type": schema.StringAttribute{
						MarkdownDescription: "`user` or `schedule`.", Required: true,
						Validators: []validator.String{stringvalidator.OneOf("user", "schedule")},
					},
					"target_id": schema.StringAttribute{
						MarkdownDescription: "Public ID of the user or of the `uptimewarden_on_call_schedule` to page.",
						Required:            true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
					},
					"wait_minutes": schema.Int64Attribute{
						MarkdownDescription: "Minutes to wait before the next step (0-1440). Default 5.",
						Optional:            true, Computed: true, Default: int64default.StaticInt64(5),
						Validators: []validator.Int64{int64validator.Between(0, 1440)},
					},
					"channels": schema.SetAttribute{
						MarkdownDescription: "Channels used at this step (`email`, `sms`, `push`, `voice`, …). Default `email`, `sms`, `push`.",
						ElementType:         types.StringType, Optional: true, Computed: true,
						Default:    setdefault.StaticValue(stringSet(defaultStepChannels)),
						Validators: []validator.Set{setvalidator.SizeAtLeast(1)},
					},
					"channel_min_severity": schema.MapAttribute{
						MarkdownDescription: "Per-channel severity gate: channel → the lowest severity (1 Critical … 4 Low) that still uses it, e.g. `{ voice = 1 }` calls only for Critical. Keys must be in `channels`.",
						ElementType:         types.Int64Type, Optional: true,
					},
				}},
			},
		},
	}
}

func (r *escalationPolicyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c := configureClient(req, resp); c != nil {
		r.client = c
	}
}

func policyRequest(ctx context.Context, m *policyResourceModel) (client.OnCallPolicyRequest, diag.Diagnostics) {
	var d diag.Diagnostics
	out := client.OnCallPolicyRequest{Name: m.Name.ValueString(), RepeatCount: m.RepeatCount.ValueInt64()}
	for i, s := range m.Steps {
		channels, dd := setStrings(ctx, s.Channels)
		d.Append(dd...)
		step := client.EscalationStep{
			StepOrder: int64(i), TargetType: s.TargetType.ValueString(), TargetPublicID: s.TargetID.ValueString(),
			WaitMinutes: s.WaitMinutes.ValueInt64(), Channels: channels,
		}
		if isSet(s.ChannelMinSev) {
			step.ChannelMinSev = map[string]int64{}
			d.Append(s.ChannelMinSev.ElementsAs(ctx, &step.ChannelMinSev, false)...)
		}
		out.Steps = append(out.Steps, step)
	}
	return out, d
}

func policyToState(p *client.OnCallPolicy, m *policyResourceModel) {
	m.ID = types.StringValue(p.PublicID)
	m.Name = types.StringValue(p.Name)
	m.RepeatCount = types.Int64Value(p.RepeatCount)
	steps := append([]client.EscalationStep(nil), p.Steps...)
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].StepOrder < steps[j].StepOrder })
	out := make([]stepModel, 0, len(steps))
	for _, s := range steps {
		sev := types.MapNull(types.Int64Type)
		if len(s.ChannelMinSev) > 0 {
			vals := map[string]attr.Value{}
			for k, v := range s.ChannelMinSev {
				vals[k] = types.Int64Value(v)
			}
			sev = types.MapValueMust(types.Int64Type, vals)
		}
		out = append(out, stepModel{
			TargetType: types.StringValue(s.TargetType), TargetID: types.StringValue(s.TargetPublicID),
			WaitMinutes: types.Int64Value(s.WaitMinutes), Channels: stringSet(s.Channels), ChannelMinSev: sev,
		})
	}
	m.Steps = out
}

func (r *escalationPolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan policyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, d := policyRequest(ctx, &plan)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.CreateOnCallPolicy(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Error creating escalation policy", err.Error())
		return
	}
	policyToState(p, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *escalationPolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state policyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.GetOnCallPolicy(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFoundErr(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading escalation policy", err.Error())
		return
	}
	policyToState(p, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *escalationPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, prior policyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, d := policyRequest(ctx, &plan)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.UpdateOnCallPolicy(ctx, prior.ID.ValueString(), body)
	if err != nil {
		resp.Diagnostics.AddError("Error updating escalation policy", err.Error())
		return
	}
	policyToState(p, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *escalationPolicyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state policyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteOnCallPolicy(ctx, state.ID.ValueString()); err != nil && !client.IsNotFoundErr(err) {
		resp.Diagnostics.AddError("Error deleting escalation policy", err.Error())
	}
}

// ImportState supports `terraform import uptimewarden_escalation_policy.x <publicId>`.
func (r *escalationPolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	p, err := r.client.GetOnCallPolicy(ctx, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error importing escalation policy", err.Error())
		return
	}
	var state policyResourceModel
	policyToState(p, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ---------------------------------------------------------------------------
// uptimewarden_on_call_schedule
// ---------------------------------------------------------------------------

var _ resource.Resource = &onCallScheduleResource{}
var _ resource.ResourceWithImportState = &onCallScheduleResource{}

// NewOnCallScheduleResource is registered in provider.go.
func NewOnCallScheduleResource() resource.Resource { return &onCallScheduleResource{} }

type onCallScheduleResource struct{ client *client.Client }

type onCallScheduleModel struct {
	ID       types.String `tfsdk:"id"`
	Name     types.String `tfsdk:"name"`
	Timezone types.String `tfsdk:"timezone"`
	Members  types.Set    `tfsdk:"members"`
}

type memberModel struct {
	UserID    types.String `tfsdk:"user_id"`
	DayOfWeek types.Int64  `tfsdk:"day_of_week"`
}

var memberAttrTypes = map[string]attr.Type{"user_id": types.StringType, "day_of_week": types.Int64Type}

func (r *onCallScheduleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_on_call_schedule"
}

func (r *onCallScheduleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a weekly on-call rotation (`/api/v1/on-call/schedules`): who is on call on each day of the " +
			"week. An `uptimewarden_escalation_policy` step pages it with `target_type = \"schedule\"`. Requires the " +
			"`on_call:read` and `on_call:write` permissions. Overrides are managed in the dashboard.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Public ID of the schedule (ULID).",
				Computed:            true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name (1-255 characters).", Required: true,
				Validators: []validator.String{stringvalidator.LengthBetween(1, 255)},
			},
			"timezone": schema.StringAttribute{
				MarkdownDescription: "IANA time zone the days are counted in, e.g. `Europe/Istanbul`. Default `UTC`.",
				Optional:            true, Computed: true, Default: stringdefault.StaticString("UTC"),
				Validators: []validator.String{stringvalidator.LengthBetween(1, 64)},
			},
			"members": schema.SetNestedAttribute{
				MarkdownDescription: "Who is on call on which day (at most one person per day).",
				Optional:            true,
				Validators:          []validator.Set{setvalidator.SizeAtMost(7)},
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"user_id": schema.StringAttribute{
						MarkdownDescription: "Public ID of the user (you or a team member).", Required: true,
						Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
					},
					"day_of_week": schema.Int64Attribute{
						MarkdownDescription: "Day of the week, `0` = Sunday … `6` = Saturday.", Required: true,
						Validators: []validator.Int64{int64validator.Between(0, 6)},
					},
				}},
			},
		},
	}
}

func (r *onCallScheduleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if c := configureClient(req, resp); c != nil {
		r.client = c
	}
}

func scheduleRequest(ctx context.Context, m *onCallScheduleModel) (client.OnCallScheduleRequest, diag.Diagnostics) {
	var d diag.Diagnostics
	out := client.OnCallScheduleRequest{Name: m.Name.ValueString(), Timezone: m.Timezone.ValueString(), Members: []client.OnCallMember{}}
	if isSet(m.Members) {
		var members []memberModel
		d.Append(m.Members.ElementsAs(ctx, &members, false)...)
		sort.Slice(members, func(i, j int) bool { return members[i].DayOfWeek.ValueInt64() < members[j].DayOfWeek.ValueInt64() })
		for _, x := range members {
			out.Members = append(out.Members, client.OnCallMember{UserPublicID: x.UserID.ValueString(), DayOfWeek: x.DayOfWeek.ValueInt64()})
		}
	}
	return out, d
}

func scheduleToState(s *client.OnCallSchedule, m *onCallScheduleModel) {
	m.ID = types.StringValue(s.PublicID)
	m.Name = types.StringValue(s.Name)
	m.Timezone = types.StringValue(s.Timezone)
	if len(s.Members) == 0 && (m.Members.IsNull() || m.Members.IsUnknown()) {
		m.Members = types.SetNull(types.ObjectType{AttrTypes: memberAttrTypes})
		return
	}
	vals := make([]attr.Value, 0, len(s.Members))
	for _, x := range s.Members {
		vals = append(vals, types.ObjectValueMust(memberAttrTypes, map[string]attr.Value{
			"user_id": types.StringValue(x.UserPublicID), "day_of_week": types.Int64Value(x.DayOfWeek),
		}))
	}
	m.Members = types.SetValueMust(types.ObjectType{AttrTypes: memberAttrTypes}, vals)
}

func (r *onCallScheduleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan onCallScheduleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, d := scheduleRequest(ctx, &plan)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	s, err := r.client.CreateOnCallSchedule(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Error creating on-call schedule", err.Error())
		return
	}
	scheduleToState(s, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *onCallScheduleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state onCallScheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	s, err := r.client.GetOnCallSchedule(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFoundErr(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading on-call schedule", err.Error())
		return
	}
	scheduleToState(s, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *onCallScheduleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, prior onCallScheduleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, d := scheduleRequest(ctx, &plan)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	s, err := r.client.UpdateOnCallSchedule(ctx, prior.ID.ValueString(), body)
	if err != nil {
		resp.Diagnostics.AddError("Error updating on-call schedule", err.Error())
		return
	}
	scheduleToState(s, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *onCallScheduleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state onCallScheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteOnCallSchedule(ctx, state.ID.ValueString()); err != nil && !client.IsNotFoundErr(err) {
		resp.Diagnostics.AddError("Error deleting on-call schedule",
			err.Error()+"\n\nA schedule that an escalation policy still pages cannot be deleted; remove it from the policy first.")
	}
}

// ImportState supports `terraform import uptimewarden_on_call_schedule.x <publicId>`.
func (r *onCallScheduleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	s, err := r.client.GetOnCallSchedule(ctx, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error importing on-call schedule", err.Error())
		return
	}
	state := onCallScheduleModel{Members: types.SetNull(types.ObjectType{AttrTypes: memberAttrTypes})}
	scheduleToState(s, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
