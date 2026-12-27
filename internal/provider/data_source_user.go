package drone

import (
	"context"
	"fmt"
	"regexp"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &UserDataSource{}
	_ datasource.DataSourceWithConfigure = &UserDataSource{}
)

type UserDataSource struct {
	client drone.Client
}

type UserDataSourceModel struct {
	ID      types.String `tfsdk:"id"`
	Active  types.Bool   `tfsdk:"active"`
	Admin   types.Bool   `tfsdk:"admin"`
	Email   types.String `tfsdk:"email"`
	Login   types.String `tfsdk:"login"`
	Machine types.Bool   `tfsdk:"machine"`
}

func NewUserDataSource() datasource.DataSource {
	return &UserDataSource{}
}

func (d *UserDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func (d *UserDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Data source for retrieving a Drone user",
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
				Required:            true,
				MarkdownDescription: "Login name",
				Validators: []validator.String{
					stringvalidator.RegexMatches(
						regexp.MustCompile(`\S`),
						"Login must not be empty or whitespace",
					),
				},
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

func (d *UserDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *UserDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data UserDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	login := data.Login.ValueString()
	user, err := d.client.User(login)
	if err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Failed to read Drone user with id: %s", login),
			err.Error(),
		)
		return
	}

	data.ID = types.StringValue(login)
	data.Active = types.BoolValue(user.Active)
	data.Admin = types.BoolValue(user.Admin)
	data.Email = types.StringValue(user.Email)
	data.Login = types.StringValue(user.Login)
	data.Machine = types.BoolValue(user.Machine)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
