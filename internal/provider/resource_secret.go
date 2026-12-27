package drone

import (
	"context"
	"fmt"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mavimo/terraform-provider-drone/internal/provider/utils"
)

var (
	_ resource.Resource                = &SecretResource{}
	_ resource.ResourceWithConfigure   = &SecretResource{}
	_ resource.ResourceWithImportState = &SecretResource{}
)

type SecretResource struct {
	client drone.Client
}

type SecretResourceModel struct {
	ID                     types.String `tfsdk:"id"`
	AllowOnPullRequest     types.Bool   `tfsdk:"allow_on_pull_request"`
	AllowPushOnPullRequest types.Bool   `tfsdk:"allow_push_on_pull_request"`
	Name                   types.String `tfsdk:"name"`
	Repository             types.String `tfsdk:"repository"`
	Value                  types.String `tfsdk:"value"`
}

func NewSecretResource() resource.Resource {
	return &SecretResource{}
}

func (r *SecretResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret"
}

func (r *SecretResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage a repository secret.",
		Attributes: map[string]schema.Attribute{
			"allow_on_pull_request": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Allow retrieving the secret on pull requests",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
			"allow_push_on_pull_request": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Allow retrieving the secret for push on pull requests",
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Secret name",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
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
			"value": schema.StringAttribute{
				Required:            true,
				Sensitive:           true,
				MarkdownDescription: "Secret value",
			},
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The string representation of the secret.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *SecretResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *SecretResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data SecretResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, err := utils.ParseRepo(data.Repository.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository", err.Error())
		return
	}

	secret, err := r.client.SecretCreate(owner, repo, &drone.Secret{
		Name:            data.Name.ValueString(),
		Data:            data.Value.ValueString(),
		PullRequest:     data.AllowOnPullRequest.ValueBool(),
		PullRequestPush: data.AllowPushOnPullRequest.ValueBool(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to Create Drone Secret", err.Error())
		return
	}

	setSecretState(&data, owner, repo, secret)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SecretResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data SecretResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, name, err := utils.ParseId(data.ID.ValueString(), "secret_password")
	if err != nil {
		resp.Diagnostics.AddError("Invalid Secret ID", err.Error())
		return
	}

	secret, err := r.client.Secret(owner, repo, name)
	if err != nil {
		if isNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			fmt.Sprintf("failed to read Drone Secret: %s/%s/%s", owner, repo, name),
			err.Error(),
		)
		return
	}
	if secret == nil || secret.Name != name {
		resp.State.RemoveResource(ctx)
		return
	}

	setSecretState(&data, owner, repo, secret)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SecretResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data SecretResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, err := utils.ParseRepo(data.Repository.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository", err.Error())
		return
	}

	secret, err := r.client.SecretUpdate(owner, repo, &drone.Secret{
		Name:            data.Name.ValueString(),
		Data:            data.Value.ValueString(),
		PullRequest:     data.AllowOnPullRequest.ValueBool(),
		PullRequestPush: data.AllowPushOnPullRequest.ValueBool(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to Update Drone Secret", err.Error())
		return
	}

	setSecretState(&data, owner, repo, secret)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SecretResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data SecretResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, name, err := utils.ParseId(data.ID.ValueString(), "secret_password")
	if err != nil {
		resp.Diagnostics.AddError("Invalid Secret ID", err.Error())
		return
	}

	if err := r.client.SecretDelete(owner, repo, name); err != nil && !isNotFoundError(err) {
		resp.Diagnostics.AddError("Failed to Delete Drone Secret", err.Error())
		return
	}
}

func (r *SecretResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func setSecretState(data *SecretResourceModel, owner, repo string, secret *drone.Secret) {
	data.ID = types.StringValue(fmt.Sprintf("%s/%s/%s", owner, repo, secret.Name))
	data.Repository = types.StringValue(fmt.Sprintf("%s/%s", owner, repo))
	data.Name = types.StringValue(secret.Name)
	data.AllowOnPullRequest = types.BoolValue(secret.PullRequest)
	data.AllowPushOnPullRequest = types.BoolValue(secret.PullRequestPush)
}
