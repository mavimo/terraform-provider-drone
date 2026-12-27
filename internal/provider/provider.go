package drone

import (
	"context"
	"crypto/tls"
	"net/http"
	"os"
	"strings"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"golang.org/x/oauth2"
)

var _ provider.Provider = &DroneProvider{}

type DroneProvider struct {
	version string
}

type DroneProviderModel struct {
	Server types.String `tfsdk:"server"`
	Token  types.String `tfsdk:"token"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &DroneProvider{
			version: version,
		}
	}
}

func (p *DroneProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "drone"
	resp.Version = p.version
}

func (p *DroneProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The Drone provider provides resources to interact with a Drone instance.",
		Attributes: map[string]schema.Attribute{
			"server": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The Drone servers url, It must be provided, but can also be sourced from the `DRONE_SERVER` environment variable.",
			},
			"token": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "The Drone servers api token, It must be provided, but can also be sourced from the `DRONE_TOKEN` environment variable.",
			},
		},
	}
}

func (p *DroneProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data DroneProviderModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	server := os.Getenv("DRONE_SERVER")
	if !data.Server.IsNull() {
		server = data.Server.ValueString()
	}

	token := os.Getenv("DRONE_TOKEN")
	if !data.Token.IsNull() {
		token = data.Token.ValueString()
	}

	if server == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("server"),
			"Missing Drone Server URL",
			"The Drone server URL must be provided via the server attribute or the DRONE_SERVER environment variable.",
		)
	}

	if token == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("token"),
			"Missing Drone API Token",
			"The Drone API token must be provided via the token attribute or the DRONE_TOKEN environment variable.",
		)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	config := new(oauth2.Config)
	tlsConfig := &tls.Config{
		InsecureSkipVerify: false,
	}

	auther := config.Client(
		ctx,
		&oauth2.Token{
			AccessToken: token,
		},
	)

	trans, _ := auther.Transport.(*oauth2.Transport)
	trans.Base = &http.Transport{
		TLSClientConfig: tlsConfig,
		Proxy:           http.ProxyFromEnvironment,
	}

	client := drone.NewClient(server, auther)

	if _, err := client.Self(); err != nil {
		resp.Diagnostics.AddError("Drone Client Failed", err.Error())
		return
	}

	resp.DataSourceData = client
	resp.ResourceData = client
}

func (p *DroneProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewRepoResource,
		NewSecretResource,
		NewOrgSecretResource,
		NewUserResource,
		NewCronResource,
		NewTemplateResource,
	}
}

func (p *DroneProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewCronDataSource,
		NewCronsDataSource,
		NewRepoDataSource,
		NewReposDataSource,
		NewTemplateDataSource,
		NewTemplatesDataSource,
		NewUserDataSource,
		NewUsersDataSource,
		NewUserSelfDataSource,
	}
}

func isNotFoundError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "client error 404")
}
