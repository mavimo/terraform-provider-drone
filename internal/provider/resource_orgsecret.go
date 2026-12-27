package drone

import (
	"context"
	"fmt"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mavimo/terraform-provider-drone/internal/provider/utils"
)

var (
	_ resource.Resource                = &OrgSecretResource{}
	_ resource.ResourceWithConfigure   = &OrgSecretResource{}
	_ resource.ResourceWithImportState = &OrgSecretResource{}
)

type OrgSecretResource struct {
	client drone.Client
}

type OrgSecretResourceModel struct {
	ID                     types.String `tfsdk:"id"`
	Namespace              types.String `tfsdk:"namespace"`
	Name                   types.String `tfsdk:"name"`
	Value                  types.String `tfsdk:"value"`
	AllowOnPullRequest     types.Bool   `tfsdk:"allow_on_pull_request"`
	AllowPushOnPullRequest types.Bool   `tfsdk:"allow_push_on_pull_request"`
}

func NewOrgSecretResource() resource.Resource {
	return &OrgSecretResource{}
}

func (r *OrgSecretResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_orgsecret"
}

func (r *OrgSecretResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage a org secret.",
		Attributes: map[string]schema.Attribute{
			"namespace": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Organization name",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Secret name",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"value": schema.StringAttribute{
				Required:            true,
				Sensitive:           true,
				MarkdownDescription: "Secret value",
			},
			"allow_on_pull_request": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Allow retrieving the secret on pull requests.",
			},
			"allow_push_on_pull_request": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Allow retrieving the secret for push on pull requests",
			},
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The string representation of the organization secret.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *OrgSecretResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *OrgSecretResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data OrgSecretResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace := data.Namespace.ValueString()
	secret, err := r.client.OrgSecretCreate(namespace, &drone.Secret{
		Name:            data.Name.ValueString(),
		Data:            data.Value.ValueString(),
		PullRequest:     data.AllowOnPullRequest.ValueBool(),
		PullRequestPush: data.AllowPushOnPullRequest.ValueBool(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to Create Drone Org Secret", err.Error())
		return
	}

	setOrgSecretState(&data, namespace, secret)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *OrgSecretResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data OrgSecretResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace, name, err := utils.ParseOrgId(data.ID.ValueString(), "secret_password")
	if err != nil {
		resp.Diagnostics.AddError("Invalid Organization Secret ID", err.Error())
		return
	}

	secret, err := r.client.OrgSecret(namespace, name)
	if err != nil {
		if isNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			fmt.Sprintf("failed to read Drone Org Secret: %s/%s", namespace, name),
			err.Error(),
		)
		return
	}
	if secret == nil || secret.Name != name {
		resp.State.RemoveResource(ctx)
		return
	}

	setOrgSecretState(&data, namespace, secret)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *OrgSecretResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data OrgSecretResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace, _, err := utils.ParseOrgId(data.ID.ValueString(), "secret_password")
	if err != nil {
		resp.Diagnostics.AddError("Invalid Organization Secret ID", err.Error())
		return
	}

	secret, err := r.client.OrgSecretUpdate(namespace, &drone.Secret{
		Name:            data.Name.ValueString(),
		Data:            data.Value.ValueString(),
		PullRequest:     data.AllowOnPullRequest.ValueBool(),
		PullRequestPush: data.AllowPushOnPullRequest.ValueBool(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to Update Drone Org Secret", err.Error())
		return
	}

	setOrgSecretState(&data, namespace, secret)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *OrgSecretResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data OrgSecretResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace, name, err := utils.ParseOrgId(data.ID.ValueString(), "secret_password")
	if err != nil {
		resp.Diagnostics.AddError("Invalid Organization Secret ID", err.Error())
		return
	}

	if err := r.client.OrgSecretDelete(namespace, name); err != nil && !isNotFoundError(err) {
		resp.Diagnostics.AddError("Failed to Delete Drone Org Secret", err.Error())
		return
	}
}

func (r *OrgSecretResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func setOrgSecretState(data *OrgSecretResourceModel, namespace string, secret *drone.Secret) {
	data.ID = types.StringValue(fmt.Sprintf("%s/%s", namespace, secret.Name))
	data.Namespace = types.StringValue(namespace)
	data.Name = types.StringValue(secret.Name)
	data.AllowOnPullRequest = types.BoolValue(secret.PullRequest)
	data.AllowPushOnPullRequest = types.BoolValue(secret.PullRequestPush)
}
