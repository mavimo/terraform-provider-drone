package drone

import (
	"context"
	"fmt"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mavimo/terraform-provider-drone/internal/provider/utils"
)

var (
	_ resource.Resource                = &RepoResource{}
	_ resource.ResourceWithConfigure   = &RepoResource{}
	_ resource.ResourceWithImportState = &RepoResource{}
)

type RepoResource struct {
	client drone.Client
}

type RepoResourceModel struct {
	ID            types.String `tfsdk:"id"`
	CancelPulls   types.Bool   `tfsdk:"cancel_pulls"`
	CancelPush    types.Bool   `tfsdk:"cancel_push"`
	CancelRunning types.Bool   `tfsdk:"cancel_running"`
	Configuration types.String `tfsdk:"configuration"`
	IgnoreForks   types.Bool   `tfsdk:"ignore_forks"`
	IgnorePulls   types.Bool   `tfsdk:"ignore_pulls"`
	Repository    types.String `tfsdk:"repository"`
	Protected     types.Bool   `tfsdk:"protected"`
	Timeout       types.Int64  `tfsdk:"timeout"`
	Trusted       types.Bool   `tfsdk:"trusted"`
	Visibility    types.String `tfsdk:"visibility"`
}

func NewRepoResource() resource.Resource {
	return &RepoResource{}
}

func (r *RepoResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repo"
}

func (r *RepoResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Activate and configure a repository.",
		Attributes: map[string]schema.Attribute{
			"cancel_pulls": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Automatically cancel pending pull request builds",
			},
			"cancel_push": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Automatically cancel pending push builds",
			},
			"cancel_running": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Automatically cancel running builds if newer commit pushed",
			},
			"configuration": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(".drone.yml"),
				MarkdownDescription: "Drone Configuration file Defaults to `.drone.yml`.",
			},
			"ignore_forks": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Disable build for pull requests",
			},
			"ignore_pulls": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Disable build for forks",
			},
			"repository": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Repository name",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					repoSlugValidator(),
				},
			},
			"protected": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Repository is protected",
			},
			"timeout": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(60),
				MarkdownDescription: "Build execution timeout in minutes Defaults to `60`.",
			},
			"trusted": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Repository is trusted",
			},
			"visibility": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("private"),
				MarkdownDescription: "Repository visibility Defaults to `private`.",
			},
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The string representation of the repository.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *RepoResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(drone.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected drone.Client, got: %T.", req.ProviderData))
		return
	}

	r.client = client
}

func (r *RepoResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data RepoResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if _, err := r.client.RepoListSync(); err != nil {
		resp.Diagnostics.AddError("Failed to Sync Repositories", err.Error())
		return
	}

	owner, repo, err := utils.ParseRepo(data.Repository.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository", err.Error())
		return
	}

	existing, err := r.client.Repo(owner, repo)
	if err != nil {
		resp.Diagnostics.AddError("Failed to Read Drone Repo", err.Error())
		return
	}

	repository, err := r.client.RepoUpdate(owner, repo, buildRepoPatch(&data))
	if err != nil {
		resp.Diagnostics.AddError("Failed to Update Drone Repo", err.Error())
		return
	}

	if !existing.Active {
		if _, err := r.client.RepoEnable(owner, repo); err != nil {
			resp.Diagnostics.AddError("Failed to Enable Drone Repo", err.Error())
			return
		}
	}

	setRepoState(&data, repository)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *RepoResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data RepoResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, err := utils.ParseRepo(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository ID", err.Error())
		return
	}

	repository, err := r.client.Repo(owner, repo)
	if err != nil {
		if isNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			fmt.Sprintf("failed to read Drone Repo: %s/%s", owner, repo),
			err.Error(),
		)
		return
	}
	if repository == nil || repository.Namespace != owner || repository.Name != repo {
		resp.State.RemoveResource(ctx)
		return
	}

	setRepoState(&data, repository)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *RepoResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data RepoResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, err := utils.ParseRepo(data.Repository.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository", err.Error())
		return
	}

	repository, err := r.client.RepoUpdate(owner, repo, buildRepoPatch(&data))
	if err != nil {
		resp.Diagnostics.AddError("Failed to Update Drone Repo", err.Error())
		return
	}

	setRepoState(&data, repository)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *RepoResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data RepoResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, err := utils.ParseRepo(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository ID", err.Error())
		return
	}

	if err := r.client.RepoDisable(owner, repo); err != nil {
		resp.Diagnostics.AddError("Failed to Disable Drone Repo", err.Error())
		return
	}
}

func (r *RepoResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func buildRepoPatch(data *RepoResourceModel) *drone.RepoPatch {
	trusted := data.Trusted.ValueBool()
	protected := data.Protected.ValueBool()
	timeout := data.Timeout.ValueInt64()
	visibility := data.Visibility.ValueString()
	config := data.Configuration.ValueString()
	cancelPulls := data.CancelPulls.ValueBool()
	cancelPush := data.CancelPush.ValueBool()
	cancelRunning := data.CancelRunning.ValueBool()
	ignoreForks := data.IgnoreForks.ValueBool()
	ignorePulls := data.IgnorePulls.ValueBool()

	return &drone.RepoPatch{
		Config:        &config,
		Protected:     &protected,
		Trusted:       &trusted,
		Timeout:       &timeout,
		Visibility:    &visibility,
		IgnoreForks:   &ignoreForks,
		IgnorePulls:   &ignorePulls,
		CancelPulls:   &cancelPulls,
		CancelPush:    &cancelPush,
		CancelRunning: &cancelRunning,
	}
}

func setRepoState(data *RepoResourceModel, repository *drone.Repo) {
	slug := fmt.Sprintf("%s/%s", repository.Namespace, repository.Name)
	data.ID = types.StringValue(slug)
	data.Repository = types.StringValue(slug)
	data.Trusted = types.BoolValue(repository.Trusted)
	data.Protected = types.BoolValue(repository.Protected)
	data.Timeout = types.Int64Value(repository.Timeout)
	data.Visibility = types.StringValue(repository.Visibility)
	data.Configuration = types.StringValue(repository.Config)
	data.CancelPulls = types.BoolValue(repository.CancelPulls)
	data.CancelPush = types.BoolValue(repository.CancelPush)
	data.CancelRunning = types.BoolValue(repository.CancelRunning)
	data.IgnoreForks = types.BoolValue(repository.IgnoreForks)
	data.IgnorePulls = types.BoolValue(repository.IgnorePulls)
}
