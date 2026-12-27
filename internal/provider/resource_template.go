package drone

import (
	"context"
	"fmt"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mavimo/terraform-provider-drone/internal/provider/utils"
)

var (
	_ resource.Resource                = &TemplateResource{}
	_ resource.ResourceWithConfigure   = &TemplateResource{}
	_ resource.ResourceWithImportState = &TemplateResource{}
)

type TemplateResource struct {
	client drone.Client
}

type TemplateResourceModel struct {
	ID        types.String `tfsdk:"id"`
	Namespace types.String `tfsdk:"namespace"`
	Name      types.String `tfsdk:"name"`
	Data      types.String `tfsdk:"data"`
}

func NewTemplateResource() resource.Resource {
	return &TemplateResource{}
}

func (r *TemplateResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_template"
}

func (r *TemplateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage a template.",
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
				MarkdownDescription: "Template name, it should end with one of the supported extensions (`yaml`, `json`, `jsonnet` or `starlark`)",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					templateNameExtensionValidator{},
				},
			},
			"data": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Template content",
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

func (r *TemplateResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *TemplateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data TemplateResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace := data.Namespace.ValueString()
	template, err := r.client.TemplateCreate(namespace, &drone.Template{
		Name: data.Name.ValueString(),
		Data: data.Data.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to Create Drone Template", err.Error())
		return
	}

	setTemplateState(&data, namespace, template)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *TemplateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data TemplateResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace, name, err := utils.ParseOrgId(data.ID.ValueString(), "template")
	if err != nil {
		resp.Diagnostics.AddError("Invalid Template ID", err.Error())
		return
	}

	template, err := r.client.Template(namespace, name)
	if err != nil {
		if isNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			fmt.Sprintf("failed to read Template: %s/%s", namespace, name),
			err.Error(),
		)
		return
	}
	if template == nil || template.Name != name {
		resp.State.RemoveResource(ctx)
		return
	}

	setTemplateState(&data, namespace, template)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *TemplateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data TemplateResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace, name, err := utils.ParseOrgId(data.ID.ValueString(), "template")
	if err != nil {
		resp.Diagnostics.AddError("Invalid Template ID", err.Error())
		return
	}

	template, err := r.client.TemplateUpdate(namespace, name, &drone.Template{
		Name: data.Name.ValueString(),
		Data: data.Data.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to Update Drone Template", err.Error())
		return
	}

	setTemplateState(&data, namespace, template)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *TemplateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data TemplateResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace, name, err := utils.ParseOrgId(data.ID.ValueString(), "template")
	if err != nil {
		resp.Diagnostics.AddError("Invalid Template ID", err.Error())
		return
	}

	if err := r.client.TemplateDelete(namespace, name); err != nil && !isNotFoundError(err) {
		resp.Diagnostics.AddError("Failed to Delete Drone Template", err.Error())
		return
	}
}

func (r *TemplateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func setTemplateState(data *TemplateResourceModel, namespace string, template *drone.Template) {
	data.ID = types.StringValue(fmt.Sprintf("%s/%s", namespace, template.Name))
	data.Namespace = types.StringValue(namespace)
	data.Name = types.StringValue(template.Name)
	data.Data = types.StringValue(template.Data)
}
