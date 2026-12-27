package drone

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func makeDSConfig(t *testing.T, ds datasource.DataSource, model interface{}) tfsdk.Config {
	t.Helper()
	ctx := context.Background()
	var schemaResp datasource.SchemaResponse
	ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema error: %#v", schemaResp.Diagnostics)
	}
	st := tfsdk.State{Schema: schemaResp.Schema}
	if model != nil {
		if diags := st.Set(ctx, model); diags.HasError() {
			t.Fatalf("failed to build config: %#v", diags)
		}
	}
	return tfsdk.Config{Raw: st.Raw, Schema: schemaResp.Schema}
}

func TestDataSourcesConfigure(t *testing.T) {
	ctx := context.Background()
	dsList := []struct {
		name string
		new  func() datasource.DataSource
	}{
		{"cron", NewCronDataSource},
		{"crons", NewCronsDataSource},
		{"repo", NewRepoDataSource},
		{"repos", NewReposDataSource},
		{"template", NewTemplateDataSource},
		{"templates", NewTemplatesDataSource},
		{"user", NewUserDataSource},
		{"user_self", NewUserSelfDataSource},
		{"users", NewUsersDataSource},
	}

	for _, tc := range dsList {
		t.Run(tc.name, func(t *testing.T) {
			ds := tc.new().(datasource.DataSourceWithConfigure)

			var nilResp datasource.ConfigureResponse
			ds.Configure(ctx, datasource.ConfigureRequest{ProviderData: nil}, &nilResp)
			if nilResp.Diagnostics.HasError() {
				t.Fatalf("unexpected error for nil ProviderData: %#v", nilResp.Diagnostics)
			}

			var badResp datasource.ConfigureResponse
			ds.Configure(ctx, datasource.ConfigureRequest{ProviderData: "wrong-type"}, &badResp)
			if !badResp.Diagnostics.HasError() {
				t.Fatal("expected error for wrong ProviderData type")
			}

			var okResp datasource.ConfigureResponse
			ds.Configure(ctx, datasource.ConfigureRequest{ProviderData: drone.NewClient("http://example.invalid", http.DefaultClient)}, &okResp)
			if okResp.Diagnostics.HasError() {
				t.Fatalf("unexpected error for valid ProviderData: %#v", okResp.Diagnostics)
			}
		})
	}
}

func TestDataSourcesReadErrors(t *testing.T) {
	ctx := context.Background()

	srv500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"internal error"}`))
	}))
	defer srv500.Close()
	client500 := drone.NewClient(srv500.URL, srv500.Client())

	runRead := func(t *testing.T, newDS func() datasource.DataSource, model interface{}) {
		t.Helper()
		ds := newDS()
		var cResp datasource.ConfigureResponse
		ds.(datasource.DataSourceWithConfigure).Configure(ctx, datasource.ConfigureRequest{ProviderData: client500}, &cResp)
		cfg := makeDSConfig(t, ds, model)
		var sResp datasource.SchemaResponse
		ds.Schema(ctx, datasource.SchemaRequest{}, &sResp)
		resp := datasource.ReadResponse{State: tfsdk.State{Schema: sResp.Schema}}
		ds.Read(ctx, datasource.ReadRequest{Config: cfg}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected error diagnostic")
		}
	}

	t.Run("cron_invalid_repo", func(t *testing.T) {
		runRead(t, NewCronDataSource, &CronDataSourceModel{Repository: types.StringValue("invalid"), Name: types.StringValue("nightly")})
	})
	t.Run("cron_api_error", func(t *testing.T) {
		runRead(t, NewCronDataSource, &CronDataSourceModel{Repository: types.StringValue("org/repo"), Name: types.StringValue("nightly")})
	})
	t.Run("crons_invalid_repo", func(t *testing.T) {
		runRead(t, NewCronsDataSource, &CronsDataSourceModel{Repository: types.StringValue("invalid"), Names: types.ListNull(types.StringType)})
	})
	t.Run("crons_api_error", func(t *testing.T) {
		runRead(t, NewCronsDataSource, &CronsDataSourceModel{Repository: types.StringValue("org/repo"), Names: types.ListNull(types.StringType)})
	})
	t.Run("repo_sync_error", func(t *testing.T) {
		runRead(t, NewRepoDataSource, &RepoDataSourceModel{Repository: types.StringValue("org/repo")})
	})
	t.Run("repos_api_error", func(t *testing.T) {
		runRead(t, NewReposDataSource, nil)
	})
	t.Run("template_api_error", func(t *testing.T) {
		runRead(t, NewTemplateDataSource, &TemplateDataSourceModel{Namespace: types.StringValue("org"), Name: types.StringValue("a.yaml")})
	})
	t.Run("templates_api_error", func(t *testing.T) {
		runRead(t, NewTemplatesDataSource, &TemplatesDataSourceModel{Namespace: types.StringValue("org"), Names: types.ListNull(types.StringType)})
	})
	t.Run("user_api_error", func(t *testing.T) {
		runRead(t, NewUserDataSource, &UserDataSourceModel{Login: types.StringValue("octocat")})
	})
	t.Run("user_self_api_error", func(t *testing.T) {
		runRead(t, NewUserSelfDataSource, nil)
	})
	t.Run("users_api_error", func(t *testing.T) {
		runRead(t, NewUsersDataSource, nil)
	})
}

func TestDataSourceRepoInvalidSlugAfterSync(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	ds := NewRepoDataSource()
	var cResp datasource.ConfigureResponse
	ds.(datasource.DataSourceWithConfigure).Configure(ctx, datasource.ConfigureRequest{ProviderData: drone.NewClient(srv.URL, srv.Client())}, &cResp)
	cfg := makeDSConfig(t, ds, &RepoDataSourceModel{Repository: types.StringValue("invalid")})
	var sResp datasource.SchemaResponse
	ds.Schema(ctx, datasource.SchemaRequest{}, &sResp)
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: sResp.Schema}}
	ds.Read(ctx, datasource.ReadRequest{Config: cfg}, &resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected error for invalid repository slug")
	}
}
