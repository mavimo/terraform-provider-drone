package drone

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

func repoSlugValidator() validator.String {
	return stringvalidator.RegexMatches(
		regexp.MustCompile("^[^/ ]+/[^/ ]+$"),
		"Invalid repository (e.g. octocat/hello-world)",
	)
}

type templateNameExtensionValidator struct{}

func (v templateNameExtensionValidator) Description(_ context.Context) string {
	return "Template name must end with .yaml, .jsonnet, .json, or .starlark"
}

func (v templateNameExtensionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v templateNameExtensionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	name := req.ConfigValue.ValueString()
	switch filepath.Ext(name) {
	case ".yaml", ".jsonnet", ".json", ".starlark":
		return
	}

	resp.Diagnostics.AddAttributeError(
		req.Path,
		"Invalid Template Name",
		fmt.Sprintf("Template name %s do not have a valid extension", name),
	)
}
