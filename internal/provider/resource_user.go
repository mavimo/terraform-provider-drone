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
)

var (
	_ resource.Resource                = &UserResource{}
	_ resource.ResourceWithConfigure   = &UserResource{}
	_ resource.ResourceWithImportState = &UserResource{}
)

type UserResource struct {
	client drone.Client
}

type UserResourceModel struct {
	ID      types.String `tfsdk:"id"`
	Login   types.String `tfsdk:"login"`
	Active  types.Bool   `tfsdk:"active"`
	Admin   types.Bool   `tfsdk:"admin"`
	Machine types.Bool   `tfsdk:"machine"`
	Token   types.String `tfsdk:"token"`
}

func NewUserResource() resource.Resource {
	return &UserResource{}
}

func (r *UserResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func (r *UserResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage a user.",
		Attributes: map[string]schema.Attribute{
			"login": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Login name",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"active": schema.BoolAttribute{
				Required:            true,
				MarkdownDescription: "Is the user active?",
			},
			"admin": schema.BoolAttribute{
				Required:            true,
				MarkdownDescription: "Is the user an admin?",
			},
			"machine": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Is the user a machine? Defaults to `false`.",
			},
			"token": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The user's access token",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The string representation of the user.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *UserResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *UserResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data UserResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	user, err := r.client.UserCreate(&drone.User{
		Login:   data.Login.ValueString(),
		Active:  data.Active.ValueBool(),
		Admin:   data.Admin.ValueBool(),
		Machine: data.Machine.ValueBool(),
	})
	if err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("Unable to create user %s", data.Login.ValueString()),
			err.Error(),
		)
		return
	}

	setUserState(&data, user)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *UserResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data UserResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	login := data.ID.ValueString()
	user, err := r.client.User(login)
	if err != nil {
		if isNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			fmt.Sprintf("failed to read Drone user with id: %s", login),
			err.Error(),
		)
		return
	}
	if user == nil || user.Login != login {
		resp.State.RemoveResource(ctx)
		return
	}

	setUserState(&data, user)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *UserResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data UserResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	active := data.Active.ValueBool()
	admin := data.Admin.ValueBool()
	machine := data.Machine.ValueBool()

	user, err := r.client.UserUpdate(data.ID.ValueString(), &drone.UserPatch{
		Active:  &active,
		Admin:   &admin,
		Machine: &machine,
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to Update Drone User", err.Error())
		return
	}

	setUserState(&data, user)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *UserResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data UserResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.UserDelete(data.ID.ValueString()); err != nil && !isNotFoundError(err) {
		resp.Diagnostics.AddError("Failed to Delete Drone User", err.Error())
		return
	}
}

func (r *UserResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func setUserState(data *UserResourceModel, user *drone.User) {
	data.ID = types.StringValue(user.Login)
	data.Login = types.StringValue(user.Login)
	data.Active = types.BoolValue(user.Active)
	data.Machine = types.BoolValue(user.Machine)
	data.Admin = types.BoolValue(user.Admin)
	if user.Token != "" {
		data.Token = types.StringValue(user.Token)
	} else if data.Token.IsUnknown() {
		data.Token = types.StringNull()
	}
}
