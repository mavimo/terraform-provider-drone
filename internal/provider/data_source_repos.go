package drone

import (
	"context"
	"fmt"
	"sort"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mavimo/terraform-provider-drone/internal/provider/utils"
)

var (
	_ datasource.DataSource              = &ReposDataSource{}
	_ datasource.DataSourceWithConfigure = &ReposDataSource{}
)

type ReposDataSource struct {
	client drone.Client
}

type ReposDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	Repositories types.List   `tfsdk:"repositories"`
}

func NewReposDataSource() datasource.DataSource {
	return &ReposDataSource{}
}

func (d *ReposDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repos"
}

func (d *ReposDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Data source for retrieving all repositories to which the user has explicit access in the host system",
		Attributes: map[string]schema.Attribute{
			"repositories": schema.ListAttribute{
				ElementType:         types.StringType,
				Computed:            true,
				MarkdownDescription: "List of names from repositories enabled in Drone",
			},
			"id": schema.StringAttribute{
				Computed: true,
			},
		},
	}
}

func (d *ReposDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *ReposDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data ReposDataSourceModel

	repos, err := d.client.RepoListSync()
	if err != nil {
		resp.Diagnostics.AddError("Failed to retrieve repositories", err.Error())
		return
	}

	slugs := make([]string, 0, len(repos))
	for _, repo := range repos {
		slugs = append(slugs, repo.Slug)
	}
	sort.Strings(slugs)

	reposList, diags := types.ListValueFrom(ctx, types.StringType, slugs)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.ID = types.StringValue(utils.BuildChecksumID(slugs))
	data.Repositories = reposList

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
