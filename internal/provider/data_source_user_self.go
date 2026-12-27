package drone

import (
	"context"
	"fmt"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &UserSelfDataSource{}
	_ datasource.DataSourceWithConfigure = &UserSelfDataSource{}
)

type UserSelfDataSource struct {
	client drone.Client
}

type UserSelfDataSourceModel struct {
	ID      types.String `tfsdk:"id"`
	Active  types.Bool   `tfsdk:"active"`
	Admin   types.Bool   `tfsdk:"admin"`
	Email   types.String `tfsdk:"email"`
	Login   types.String `tfsdk:"login"`
	Machine types.Bool   `tfsdk:"machine"`
}

func NewUserSelfDataSource() datasource.DataSource {
	return &UserSelfDataSource{}
}

func (d *UserSelfDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user_self"
}

func (d *UserSelfDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Data source for retrieving the currently authenticated Drone user",
		Attributes: map[string]schema.Attribute{
			"active": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Is the user active?",
			},
			"admin": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Is the user an admin?",
			},
			"email": schema.StringAttribute{
				Computed: true,
			},
			"login": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Login name",
			},
			"machine": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Is the user a machine?",
			},
			"id": schema.StringAttribute{
				Computed: true,
			},
		},
	}
}

func (d *UserSelfDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(drone.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type", fmt.Sprintf("Expected drone.Client, got: %T.", req.ProviderData))
		return
	}

	d.client = client
}

func (d *UserSelfDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data UserSelfDataSourceModel

	user, err := d.client.Self()
	if err != nil {
		resp.Diagnostics.AddError(
			"Failed to read currently authenticated Drone user",
			err.Error(),
		)
		return
	}

	data.ID = types.StringValue(user.Login)
	data.Active = types.BoolValue(user.Active)
	data.Admin = types.BoolValue(user.Admin)
	data.Email = types.StringValue(user.Email)
	data.Login = types.StringValue(user.Login)
	data.Machine = types.BoolValue(user.Machine)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
