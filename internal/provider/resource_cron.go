package drone

import (
	"context"
	"fmt"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mavimo/terraform-provider-drone/internal/provider/utils"
)

var (
	_ resource.Resource                = &CronResource{}
	_ resource.ResourceWithConfigure   = &CronResource{}
	_ resource.ResourceWithImportState = &CronResource{}
)

type CronResource struct {
	client drone.Client
}

type CronResourceModel struct {
	ID         types.String `tfsdk:"id"`
	Repository types.String `tfsdk:"repository"`
	Disabled   types.Bool   `tfsdk:"disabled"`
	Event      types.String `tfsdk:"event"`
	Branch     types.String `tfsdk:"branch"`
	Name       types.String `tfsdk:"name"`
	Expr       types.String `tfsdk:"expr"`
}

func NewCronResource() resource.Resource {
	return &CronResource{}
}

func (r *CronResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cron"
}

func (r *CronResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage a repository cron job.",
		Attributes: map[string]schema.Attribute{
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
			"disabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Indicate if the cron should be disabled.",
			},
			"event": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The event for this cron job. Only allowed value is `push`.",
				Validators: []validator.String{
					stringvalidator.OneOf(drone.EventPush),
				},
			},
			"branch": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("master"),
				MarkdownDescription: "The branch to run this cron job on. Defaults to `master`.",
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Cron job name",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"expr": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("@monthly"),
				MarkdownDescription: "The cron interval. Allowed values are `@daily`, `@weekly`, `@monthly`, and `@yearly`. Defaults to `@monthly`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("@hourly", "@daily", "@weekly", "@monthly", "@yearly"),
				},
			},
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The string representation of the cron.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *CronResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *CronResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data CronResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, err := utils.ParseRepo(data.Repository.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository", err.Error())
		return
	}

	cron, err := r.client.CronCreate(owner, repo, &drone.Cron{
		Disabled: data.Disabled.ValueBool(),
		Branch:   data.Branch.ValueString(),
		Expr:     data.Expr.ValueString(),
		Event:    data.Event.ValueString(),
		Name:     data.Name.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to Create Drone Cron", err.Error())
		return
	}

	setCronState(&data, cron, owner, repo)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *CronResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data CronResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, err := utils.ParseRepo(data.Repository.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository", err.Error())
		return
	}

	cronName := data.Name.ValueString()
	cron, err := r.client.Cron(owner, repo, cronName)
	if err != nil {
		if isNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			fmt.Sprintf("failed to read Drone Cron: %s/%s/%s", owner, repo, cronName),
			err.Error(),
		)
		return
	}
	if cron == nil || cron.Name != cronName {
		resp.State.RemoveResource(ctx)
		return
	}

	setCronState(&data, cron, owner, repo)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *CronResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data CronResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, err := utils.ParseRepo(data.Repository.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository", err.Error())
		return
	}

	branch := data.Branch.ValueString()
	disabled := data.Disabled.ValueBool()
	event := data.Event.ValueString()
	cronName := data.Name.ValueString()

	cron, err := r.client.CronUpdate(owner, repo, cronName, &drone.CronPatch{
		Disabled: &disabled,
		Branch:   &branch,
		Event:    &event,
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to Update Drone Cron", err.Error())
		return
	}

	setCronState(&data, cron, owner, repo)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *CronResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data CronResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	owner, repo, err := utils.ParseRepo(data.Repository.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Repository", err.Error())
		return
	}

	if err := r.client.CronDelete(owner, repo, data.Name.ValueString()); err != nil && !isNotFoundError(err) {
		resp.Diagnostics.AddError("Failed to Delete Drone Cron", err.Error())
		return
	}
}

func (r *CronResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	user, repo, name, err := utils.ParseId(req.ID, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}

	cron, err := r.client.Cron(user, repo, name)
	if err != nil {
		resp.Diagnostics.AddError(
			fmt.Sprintf("unable to read the specified cron: %s", req.ID),
			err.Error(),
		)
		return
	}

	var data CronResourceModel
	setCronState(&data, cron, user, repo)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func setCronState(data *CronResourceModel, cron *drone.Cron, owner, repo string) {
	data.ID = types.StringValue(fmt.Sprintf("%d", cron.ID))
	data.Repository = types.StringValue(fmt.Sprintf("%s/%s", owner, repo))
	data.Branch = types.StringValue(cron.Branch)
	data.Disabled = types.BoolValue(cron.Disabled)
	data.Expr = types.StringValue(cron.Expr)
	data.Name = types.StringValue(cron.Name)
	data.Event = types.StringValue(cron.Event)
}
