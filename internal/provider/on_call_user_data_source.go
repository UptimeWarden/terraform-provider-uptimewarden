package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uptimewarden/terraform-provider-uptimewarden/internal/client"
)

// ---------------------------------------------------------------------------
// uptimewarden_on_call_user
// ---------------------------------------------------------------------------

func NewOnCallUserDataSource() datasource.DataSource { return &onCallUserDataSource{} }

type onCallUserDataSource struct{ client *client.Client }

type onCallUserModel struct {
	Email     types.String `tfsdk:"email"`
	ID        types.String `tfsdk:"id"`
	FirstName types.String `tfsdk:"first_name"`
	LastName  types.String `tfsdk:"last_name"`
	HasPhone  types.Bool   `tfsdk:"has_phone"`
	HasPush   types.Bool   `tfsdk:"has_push"`
}

func (d *onCallUserDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_on_call_user"
}

func (d *onCallUserDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a person you may put on call (you or a member of your teams) by e-mail, for " +
			"`uptimewarden_on_call_schedule.members[].user_id` and `uptimewarden_escalation_policy.steps[].target_id`. " +
			"Needs the `on_call:read` permission.",
		Attributes: map[string]schema.Attribute{
			"email":      schema.StringAttribute{MarkdownDescription: "E-mail address (case-insensitive exact match).", Required: true},
			"id":         schema.StringAttribute{MarkdownDescription: "The user's public id (ULID).", Computed: true},
			"first_name": schema.StringAttribute{MarkdownDescription: "First name.", Computed: true},
			"last_name":  schema.StringAttribute{MarkdownDescription: "Last name.", Computed: true},
			"has_phone":  schema.BoolAttribute{MarkdownDescription: "Whether the person has a phone number for SMS and voice.", Computed: true},
			"has_push":   schema.BoolAttribute{MarkdownDescription: "Whether the person has the mobile app with push on.", Computed: true},
		},
	}
}

func (d *onCallUserDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, resp)
}

func (d *onCallUserDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg onCallUserModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	users, err := d.client.ListOnCallUsers(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error listing on-call users", err.Error())
		return
	}
	email := cfg.Email.ValueString()
	var match []client.OnCallUser
	var emails []string
	for _, u := range users {
		emails = append(emails, u.Email)
		if strings.EqualFold(u.Email, email) {
			match = append(match, u)
		}
	}
	if msg := matchError("on-call user", email, len(match), emails); msg != "" {
		resp.Diagnostics.AddError("On-call user not found", msg)
		return
	}
	u := match[0]
	resp.Diagnostics.Append(resp.State.Set(ctx, onCallUserModel{
		Email:     types.StringValue(u.Email),
		ID:        types.StringValue(u.PublicID),
		FirstName: types.StringPointerValue(u.FirstName),
		LastName:  types.StringPointerValue(u.LastName),
		HasPhone:  types.BoolValue(u.HasPhone),
		HasPush:   types.BoolValue(u.HasPush),
	})...)
}
