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
	_ datasource.DataSource              = &CronDataSource{}
	_ datasource.DataSourceWithConfigure = &CronDataSource{}
)

type CronDataSource struct {
	client drone.Client
}

type CronDataSourceModel struct {
	ID         types.String `tfsdk:"id"`
	Repository types.String `tfsdk:"repository"`
	Name       types.String `tfsdk:"name"`
	Disabled   types.Bool   `tfsdk:"disabled"`
	Event      types.String `tfsdk:"event"`
	Branch     types.String `tfsdk:"branch"`
	Expr       types.String `tfsdk:"expr"`
}

func NewCronDataSource() datasource.DataSource {
	return &CronDataSource{}
}

func (d *CronDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cron"
}

func (d *CronDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Data source for retrieving a Drone cron",
		Attributes: map[string]schema.Attribute{
			"repository": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Repository name",
				Validators: []validator.String{
					repoSlugValidator(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Cron job name",
			},
			"disabled": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Indicate if the cron should be disabled.",
			},
			"event": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The event for this cron job. Only allowed value is `push`.",
			},
			"branch": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The branch to run this cron job on.",
			},
			"expr": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The cron interval. Allowed values are `@daily`, `@weekly`, `@monthly`, and `@yearly`.",
			},
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The string representation of the cron.",
			},
		},
	}
}

func (d *CronDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *CronDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data CronDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, err := utils.ParseRepo(data.Repository.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository", err.Error())
		return
	}

	cronName := data.Name.ValueString()
	cron, err := d.client.Cron(owner, repo, cronName)
	if err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("failed to read Drone Cron: %s/%s/%s", owner, repo, cronName),
			err.Error(),
		)
		return
	}

	data.ID = types.StringValue(fmt.Sprintf("%d", cron.ID))
	data.Repository = types.StringValue(fmt.Sprintf("%s/%s", owner, repo))
	data.Event = types.StringValue(cron.Event)
	data.Branch = types.StringValue(cron.Branch)
	data.Disabled = types.BoolValue(cron.Disabled)
	data.Expr = types.StringValue(cron.Expr)
	data.Name = types.StringValue(cron.Name)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
