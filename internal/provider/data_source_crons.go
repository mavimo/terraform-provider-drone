package drone

import (
	"context"
	"fmt"
	"sort"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mavimo/terraform-provider-drone/internal/provider/utils"
)

var (
	_ datasource.DataSource              = &CronsDataSource{}
	_ datasource.DataSourceWithConfigure = &CronsDataSource{}
)

type CronsDataSource struct {
	client drone.Client
}

type CronsDataSourceModel struct {
	ID         types.String `tfsdk:"id"`
	Repository types.String `tfsdk:"repository"`
	Names      types.List   `tfsdk:"names"`
}

func NewCronsDataSource() datasource.DataSource {
	return &CronsDataSource{}
}

func (d *CronsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_crons"
}

func (d *CronsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Data source for retrieving all Drone crons for a repo",
		Attributes: map[string]schema.Attribute{
			"repository": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Repository name",
				Validators: []validator.String{
					repoSlugValidator(),
				},
			},
			"names": schema.ListAttribute{
				ElementType:         types.StringType,
				Computed:            true,
				MarkdownDescription: "List with cron name for a specific repository",
			},
			"id": schema.StringAttribute{
				Computed: true,
			},
		},
	}
}

func (d *CronsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *CronsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data CronsDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, err := utils.ParseRepo(data.Repository.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository", err.Error())
		return
	}

	crons, err := d.client.CronList(owner, repo)
	if err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("failed to read Drone Crons for repo: %s/%ss", owner, repo),
			err.Error(),
		)
		return
	}

	slugs := make([]string, 0, len(crons))
	for _, cron := range crons {
		slugs = append(slugs, cron.Name)
	}
	sort.Strings(slugs)

	namesList, diags := types.ListValueFrom(ctx, types.StringType, slugs)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.ID = types.StringValue(utils.BuildChecksumID(slugs))
	data.Repository = types.StringValue(fmt.Sprintf("%s/%s", owner, repo))
	data.Names = namesList

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
