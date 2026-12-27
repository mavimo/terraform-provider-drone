package drone

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestDroneProviderMetadataAndCollections(t *testing.T) {
	ctx := context.Background()
	p := New("1.2.3")()

	var metaResp provider.MetadataResponse
	p.Metadata(ctx, provider.MetadataRequest{}, &metaResp)
	if metaResp.TypeName != "drone" {
		t.Fatalf("TypeName = %q, want %q", metaResp.TypeName, "drone")
	}
	if metaResp.Version != "1.2.3" {
		t.Fatalf("Version = %q, want %q", metaResp.Version, "1.2.3")
	}

	if got := len(p.Resources(ctx)); got != 6 {
		t.Fatalf("Resources() len = %d, want 6", got)
	}
	if got := len(p.DataSources(ctx)); got != 9 {
		t.Fatalf("DataSources() len = %d, want 9", got)
	}
}

func makeProviderConfig(t *testing.T, server, token *string) tfsdk.Config {
	t.Helper()
	ctx := context.Background()
	var schemaResp provider.SchemaResponse
	New("test")().Schema(ctx, provider.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema error: %#v", schemaResp.Diagnostics)
	}

	vals := map[string]tftypes.Value{
		"server": tftypes.NewValue(tftypes.String, nil),
		"token":  tftypes.NewValue(tftypes.String, nil),
	}
	if server != nil {
		vals["server"] = tftypes.NewValue(tftypes.String, *server)
	}
	if token != nil {
		vals["token"] = tftypes.NewValue(tftypes.String, *token)
	}

	raw := tftypes.NewValue(tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"server": tftypes.String,
			"token":  tftypes.String,
		},
	}, vals)

	return tfsdk.Config{
		Raw:    raw,
		Schema: schemaResp.Schema,
	}
}

func TestDroneProviderConfigure(t *testing.T) {
	ctx := context.Background()
	p := New("test")()

	t.Run("missing_server_and_token", func(t *testing.T) {
		t.Setenv("DRONE_SERVER", "")
		t.Setenv("DRONE_TOKEN", "")

		var resp provider.ConfigureResponse
		p.Configure(ctx, provider.ConfigureRequest{Config: makeProviderConfig(t, nil, nil)}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected error when server and token are missing")
		}
		if resp.Diagnostics.ErrorsCount() != 2 {
			t.Fatalf("expected 2 errors, got %d: %#v", resp.Diagnostics.ErrorsCount(), resp.Diagnostics)
		}
	})

	t.Run("env_vars_client_failure", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"unauthorized"}`))
		}))
		defer srv.Close()

		t.Setenv("DRONE_SERVER", srv.URL)
		t.Setenv("DRONE_TOKEN", "bad-token")

		var resp provider.ConfigureResponse
		p.Configure(ctx, provider.ConfigureRequest{Config: makeProviderConfig(t, nil, nil)}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected error when Drone returns 401")
		}
	})

	t.Run("explicit_config_success", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"login":"octocat"}`))
		}))
		defer srv.Close()

		t.Setenv("DRONE_SERVER", "")
		t.Setenv("DRONE_TOKEN", "")
		url := srv.URL
		tok := "valid-token"

		var resp provider.ConfigureResponse
		p.Configure(ctx, provider.ConfigureRequest{Config: makeProviderConfig(t, &url, &tok)}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected diagnostics: %#v", resp.Diagnostics)
		}
		if resp.ResourceData == nil || resp.DataSourceData == nil {
			t.Fatal("expected ResourceData and DataSourceData to be set")
		}
	})
}

func TestIsNotFoundError(t *testing.T) {
	if isNotFoundError(nil) {
		t.Fatal("nil error should not be not-found")
	}
	if isNotFoundError(errors.New("client error 500: boom")) {
		t.Fatal("500 error should not be not-found")
	}
	if !isNotFoundError(errors.New("client error 404: sql: no rows in result set")) {
		t.Fatal("404 error should be not-found")
	}
}

func TestTemplateNameExtensionValidator(t *testing.T) {
	ctx := context.Background()
	v := templateNameExtensionValidator{}

	if v.Description(ctx) == "" || v.MarkdownDescription(ctx) == "" {
		t.Fatal("expected non-empty validator descriptions")
	}

	for _, tc := range []struct {
		name    string
		val     types.String
		wantErr bool
	}{
		{"null", types.StringNull(), false},
		{"unknown", types.StringUnknown(), false},
		{"yaml", types.StringValue("pipeline.yaml"), false},
		{"jsonnet", types.StringValue("pipeline.jsonnet"), false},
		{"json", types.StringValue("pipeline.json"), false},
		{"starlark", types.StringValue("pipeline.starlark"), false},
		{"invalid", types.StringValue("bar.baz"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var resp validator.StringResponse
			v.ValidateString(ctx, validator.StringRequest{
				Path:        path.Root("name"),
				ConfigValue: tc.val,
			}, &resp)
			if resp.Diagnostics.HasError() != tc.wantErr {
				t.Fatalf("HasError() = %v, want %v (%#v)", resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestRepoSlugValidator(t *testing.T) {
	ctx := context.Background()
	v := repoSlugValidator()

	for _, tc := range []struct {
		name    string
		val     string
		wantErr bool
	}{
		{"valid", "octocat/hello-world", false},
		{"no_slash", "octocat", true},
		{"too_many_slashes", "a/b/c", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var resp validator.StringResponse
			v.ValidateString(ctx, validator.StringRequest{
				Path:        path.Root("repository"),
				ConfigValue: types.StringValue(tc.val),
			}, &resp)
			if resp.Diagnostics.HasError() != tc.wantErr {
				t.Fatalf("HasError() = %v, want %v (%#v)", resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
			}
		})
	}
}
