package drone

import (
	"context"
	"fmt"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mavimo/terraform-provider-drone/internal/provider/utils"
)

var (
	_ datasource.DataSource              = &RepoDataSource{}
	_ datasource.DataSourceWithConfigure = &RepoDataSource{}
)

type RepoDataSource struct {
	client drone.Client
}

type RepoDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	CancelPulls   types.Bool   `tfsdk:"cancel_pulls"`
	CancelPush    types.Bool   `tfsdk:"cancel_push"`
	CancelRunning types.Bool   `tfsdk:"cancel_running"`
	Configuration types.String `tfsdk:"configuration"`
	IgnoreForks   types.Bool   `tfsdk:"ignore_forks"`
	IgnorePulls   types.Bool   `tfsdk:"ignore_pulls"`
	Protected     types.Bool   `tfsdk:"protected"`
	Repository    types.String `tfsdk:"repository"`
	Timeout       types.Int64  `tfsdk:"timeout"`
	Trusted       types.Bool   `tfsdk:"trusted"`
	Visibility    types.String `tfsdk:"visibility"`
}

func NewRepoDataSource() datasource.DataSource {
	return &RepoDataSource{}
}

func (d *RepoDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repo"
}

func (d *RepoDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Data source for retrieving a Drone repository",
		Attributes: map[string]schema.Attribute{
			"cancel_pulls": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Automatically cancel pending pull request builds",
			},
			"cancel_push": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Automatically cancel pending push builds",
			},
			"cancel_running": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Automatically cancel running builds if newer commit pushed",
			},
			"configuration": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Drone Configuration file",
			},
			"ignore_forks": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Disable build for pull requests",
			},
			"ignore_pulls": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Disable build for forks",
			},
			"protected": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Repository is protected",
			},
			"repository": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Repository name",
				Validators: []validator.String{
					repoSlugValidator(),
				},
			},
			"timeout": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "Build execution timeout in minutes",
			},
			"trusted": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Repository is trusted",
			},
			"visibility": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Repository visibility",
			},
			"id": schema.StringAttribute{
				Computed: true,
			},
		},
	}
}

func (d *RepoDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *RepoDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data RepoDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if _, err := d.client.RepoListSync(); err != nil {
		resp.Diagnostics.AddError("Failed to Sync Repositories", err.Error())
		return
	}

	repository := data.Repository.ValueString()
	owner, name, err := utils.ParseRepo(repository)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository", err.Error())
		return
	}

	repo, err := d.client.Repo(owner, name)
	if err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Failed to read repo %s", repository),
			err.Error(),
		)
		return
	}

	data.ID = types.StringValue(repository)
	data.CancelPulls = types.BoolValue(repo.CancelPulls)
	data.CancelPush = types.BoolValue(repo.CancelPush)
	data.CancelRunning = types.BoolValue(repo.CancelRunning)
	data.Configuration = types.StringValue(repo.Config)
	data.IgnoreForks = types.BoolValue(repo.IgnoreForks)
	data.IgnorePulls = types.BoolValue(repo.IgnorePulls)
	data.Protected = types.BoolValue(repo.Protected)
	data.Timeout = types.Int64Value(repo.Timeout)
	data.Trusted = types.BoolValue(repo.Trusted)
	data.Visibility = types.StringValue(repo.Visibility)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
