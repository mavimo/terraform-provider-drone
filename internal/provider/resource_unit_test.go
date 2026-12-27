package drone

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func setupResourceWithClient(t *testing.T, newRes func() resource.Resource, client drone.Client) (resource.Resource, tfsdk.State) {
	t.Helper()
	ctx := context.Background()
	res := newRes()
	var cResp resource.ConfigureResponse
	res.(resource.ResourceWithConfigure).Configure(ctx, resource.ConfigureRequest{ProviderData: client}, &cResp)
	if cResp.Diagnostics.HasError() {
		t.Fatalf("configure error: %#v", cResp.Diagnostics)
	}
	var sResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &sResp)
	if sResp.Diagnostics.HasError() {
		t.Fatalf("schema error: %#v", sResp.Diagnostics)
	}
	return res, tfsdk.State{Schema: sResp.Schema}
}

func makePlan(t *testing.T, st tfsdk.State, model interface{}) tfsdk.Plan {
	t.Helper()
	ctx := context.Background()
	tmp := tfsdk.State{Schema: st.Schema}
	if diags := tmp.Set(ctx, model); diags.HasError() {
		t.Fatalf("failed to build plan: %#v", diags)
	}
	return tfsdk.Plan{Raw: tmp.Raw, Schema: st.Schema}
}

func makeState(t *testing.T, st tfsdk.State, model interface{}) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	tmp := tfsdk.State{Schema: st.Schema}
	if diags := tmp.Set(ctx, model); diags.HasError() {
		t.Fatalf("failed to build state: %#v", diags)
	}
	return tmp
}

func TestResourcesConfigure(t *testing.T) {
	ctx := context.Background()
	list := []struct {
		name string
		new  func() resource.Resource
	}{
		{"cron", NewCronResource},
		{"orgsecret", NewOrgSecretResource},
		{"repo", NewRepoResource},
		{"secret", NewSecretResource},
		{"template", NewTemplateResource},
		{"user", NewUserResource},
	}

	for _, tc := range list {
		t.Run(tc.name, func(t *testing.T) {
			r := tc.new().(resource.ResourceWithConfigure)

			var nilResp resource.ConfigureResponse
			r.Configure(ctx, resource.ConfigureRequest{ProviderData: nil}, &nilResp)
			if nilResp.Diagnostics.HasError() {
				t.Fatalf("unexpected error for nil ProviderData: %#v", nilResp.Diagnostics)
			}

			var badResp resource.ConfigureResponse
			r.Configure(ctx, resource.ConfigureRequest{ProviderData: 123}, &badResp)
			if !badResp.Diagnostics.HasError() {
				t.Fatal("expected error for wrong ProviderData type")
			}
		})
	}
}

func TestResourcesDeleteIdempotentOn404AndErrorOn500(t *testing.T) {
	ctx := context.Background()

	srv404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	}))
	defer srv404.Close()

	srv500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	}))
	defer srv500.Close()

	client404 := drone.NewClient(srv404.URL, srv404.Client())
	client500 := drone.NewClient(srv500.URL, srv500.Client())

	cases := []struct {
		name   string
		newRes func() resource.Resource
		model  interface{}
	}{
		{
			name:   "cron",
			newRes: NewCronResource,
			model: &CronResourceModel{
				ID:         types.StringValue("1"),
				Repository: types.StringValue("org/repo"),
				Name:       types.StringValue("nightly"),
				Event:      types.StringValue("push"),
				Branch:     types.StringValue("main"),
				Expr:       types.StringValue("@daily"),
				Disabled:   types.BoolValue(false),
			},
		},
		{
			name:   "orgsecret",
			newRes: NewOrgSecretResource,
			model: &OrgSecretResourceModel{
				ID:                     types.StringValue("org/tok"),
				Namespace:              types.StringValue("org"),
				Name:                   types.StringValue("tok"),
				Value:                  types.StringValue("val"),
				AllowOnPullRequest:     types.BoolValue(false),
				AllowPushOnPullRequest: types.BoolValue(false),
			},
		},
		{
			name:   "secret",
			newRes: NewSecretResource,
			model: &SecretResourceModel{
				ID:                     types.StringValue("org/repo/tok"),
				Repository:             types.StringValue("org/repo"),
				Name:                   types.StringValue("tok"),
				Value:                  types.StringValue("val"),
				AllowOnPullRequest:     types.BoolValue(false),
				AllowPushOnPullRequest: types.BoolValue(false),
			},
		},
		{
			name:   "template",
			newRes: NewTemplateResource,
			model: &TemplateResourceModel{
				ID:        types.StringValue("org/a.yaml"),
				Namespace: types.StringValue("org"),
				Name:      types.StringValue("a.yaml"),
				Data:      types.StringValue("kind: pipeline"),
			},
		},
		{
			name:   "user",
			newRes: NewUserResource,
			model: &UserResourceModel{
				ID:      types.StringValue("octocat"),
				Login:   types.StringValue("octocat"),
				Active:  types.BoolValue(true),
				Admin:   types.BoolValue(false),
				Machine: types.BoolValue(false),
				Token:   types.StringNull(),
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+"_404", func(t *testing.T) {
			res, st := setupResourceWithClient(t, tc.newRes, client404)
			var resp resource.DeleteResponse
			res.Delete(ctx, resource.DeleteRequest{State: makeState(t, st, tc.model)}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("expected 404 delete to succeed idempotently, got: %#v", resp.Diagnostics)
			}
		})
		t.Run(tc.name+"_500", func(t *testing.T) {
			res, st := setupResourceWithClient(t, tc.newRes, client500)
			var resp resource.DeleteResponse
			res.Delete(ctx, resource.DeleteRequest{State: makeState(t, st, tc.model)}, &resp)
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected 500 delete to return error")
			}
		})
	}
}

func TestResourceCronImportState(t *testing.T) {
	ctx := context.Background()

	t.Run("invalid_id", func(t *testing.T) {
		res, st := setupResourceWithClient(t, NewCronResource, drone.NewClient("http://example.invalid", http.DefaultClient))
		resp := resource.ImportStateResponse{State: st}
		res.(resource.ResourceWithImportState).ImportState(ctx, resource.ImportStateRequest{ID: "bad-id"}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected error for invalid import ID")
		}
	})

	t.Run("api_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"message":"boom"}`))
		}))
		defer srv.Close()

		res, st := setupResourceWithClient(t, NewCronResource, drone.NewClient(srv.URL, srv.Client()))
		resp := resource.ImportStateResponse{State: st}
		res.(resource.ResourceWithImportState).ImportState(ctx, resource.ImportStateRequest{ID: "org/repo/nightly"}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected error on API failure during import")
		}
	})

	t.Run("success", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":42,"name":"nightly","event":"push","branch":"main","expr":"@daily","disabled":false}`))
		}))
		defer srv.Close()

		res, st := setupResourceWithClient(t, NewCronResource, drone.NewClient(srv.URL, srv.Client()))
		resp := resource.ImportStateResponse{State: st}
		res.(resource.ResourceWithImportState).ImportState(ctx, resource.ImportStateRequest{ID: "org/repo/nightly"}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected diagnostics: %#v", resp.Diagnostics)
		}
	})
}

func TestResourcesCRUDErrorAndUpdatePaths(t *testing.T) {
	ctx := context.Background()

	srv500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	}))
	defer srv500.Close()
	client500 := drone.NewClient(srv500.URL, srv500.Client())

	srvOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPatch, http.MethodPost, http.MethodGet:
			_, _ = w.Write([]byte(`{"id":1,"name":"nightly","login":"octocat","namespace":"org","event":"push","branch":"main","expr":"@daily","disabled":true,"active":true,"admin":false,"machine":false,"pull_request":true,"pull_request_push":false,"data":"kind: pipeline","config":".drone.yml","timeout":30,"visibility":"private"}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srvOK.Close()
	clientOK := drone.NewClient(srvOK.URL, srvOK.Client())

	t.Run("cron_create_update_errors", func(t *testing.T) {
		res, st := setupResourceWithClient(t, NewCronResource, client500)
		model := &CronResourceModel{
			ID:         types.StringValue("1"),
			Repository: types.StringValue("org/repo"),
			Name:       types.StringValue("nightly"),
			Event:      types.StringValue("push"),
			Branch:     types.StringValue("main"),
			Expr:       types.StringValue("@daily"),
			Disabled:   types.BoolValue(false),
		}
		var cr resource.CreateResponse
		cr.State = st
		res.Create(ctx, resource.CreateRequest{Plan: makePlan(t, st, model)}, &cr)
		if !cr.Diagnostics.HasError() {
			t.Fatal("expected create error")
		}
		var ur resource.UpdateResponse
		ur.State = st
		res.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, st, model)}, &ur)
		if !ur.Diagnostics.HasError() {
			t.Fatal("expected update error")
		}
	})

	t.Run("cron_update_success", func(t *testing.T) {
		res, st := setupResourceWithClient(t, NewCronResource, clientOK)
		model := &CronResourceModel{
			ID:         types.StringValue("1"),
			Repository: types.StringValue("org/repo"),
			Name:       types.StringValue("nightly"),
			Event:      types.StringValue("push"),
			Branch:     types.StringValue("main"),
			Expr:       types.StringValue("@daily"),
			Disabled:   types.BoolValue(true),
		}
		var ur resource.UpdateResponse
		ur.State = st
		res.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, st, model)}, &ur)
		if ur.Diagnostics.HasError() {
			t.Fatalf("unexpected update error: %#v", ur.Diagnostics)
		}
	})

	t.Run("orgsecret_update_and_errors", func(t *testing.T) {
		res500, st := setupResourceWithClient(t, NewOrgSecretResource, client500)
		model := &OrgSecretResourceModel{
			ID:                     types.StringValue("org/tok"),
			Namespace:              types.StringValue("org"),
			Name:                   types.StringValue("tok"),
			Value:                  types.StringValue("val"),
			AllowOnPullRequest:     types.BoolValue(true),
			AllowPushOnPullRequest: types.BoolValue(false),
		}
		var cr resource.CreateResponse
		cr.State = st
		res500.Create(ctx, resource.CreateRequest{Plan: makePlan(t, st, model)}, &cr)
		if !cr.Diagnostics.HasError() {
			t.Fatal("expected create error")
		}
		var ur resource.UpdateResponse
		ur.State = st
		res500.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, st, model)}, &ur)
		if !ur.Diagnostics.HasError() {
			t.Fatal("expected update error")
		}

		resOK, stOK := setupResourceWithClient(t, NewOrgSecretResource, clientOK)
		var urOK resource.UpdateResponse
		urOK.State = stOK
		resOK.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, stOK, model)}, &urOK)
		if urOK.Diagnostics.HasError() {
			t.Fatalf("unexpected update error: %#v", urOK.Diagnostics)
		}
	})

	t.Run("secret_update_and_errors", func(t *testing.T) {
		res500, st := setupResourceWithClient(t, NewSecretResource, client500)
		model := &SecretResourceModel{
			ID:                     types.StringValue("org/repo/tok"),
			Repository:             types.StringValue("org/repo"),
			Name:                   types.StringValue("tok"),
			Value:                  types.StringValue("val"),
			AllowOnPullRequest:     types.BoolValue(true),
			AllowPushOnPullRequest: types.BoolValue(false),
		}
		var cr resource.CreateResponse
		cr.State = st
		res500.Create(ctx, resource.CreateRequest{Plan: makePlan(t, st, model)}, &cr)
		if !cr.Diagnostics.HasError() {
			t.Fatal("expected create error")
		}
		var ur resource.UpdateResponse
		ur.State = st
		res500.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, st, model)}, &ur)
		if !ur.Diagnostics.HasError() {
			t.Fatal("expected update error")
		}

		resOK, stOK := setupResourceWithClient(t, NewSecretResource, clientOK)
		var urOK resource.UpdateResponse
		urOK.State = stOK
		resOK.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, stOK, model)}, &urOK)
		if urOK.Diagnostics.HasError() {
			t.Fatalf("unexpected update error: %#v", urOK.Diagnostics)
		}
	})

	t.Run("template_update_and_errors", func(t *testing.T) {
		res500, st := setupResourceWithClient(t, NewTemplateResource, client500)
		model := &TemplateResourceModel{
			ID:        types.StringValue("org/a.yaml"),
			Namespace: types.StringValue("org"),
			Name:      types.StringValue("a.yaml"),
			Data:      types.StringValue("kind: pipeline"),
		}
		var cr resource.CreateResponse
		cr.State = st
		res500.Create(ctx, resource.CreateRequest{Plan: makePlan(t, st, model)}, &cr)
		if !cr.Diagnostics.HasError() {
			t.Fatal("expected create error")
		}
		var ur resource.UpdateResponse
		ur.State = st
		res500.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, st, model)}, &ur)
		if !ur.Diagnostics.HasError() {
			t.Fatal("expected update error")
		}

		resOK, stOK := setupResourceWithClient(t, NewTemplateResource, clientOK)
		var urOK resource.UpdateResponse
		urOK.State = stOK
		resOK.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, stOK, model)}, &urOK)
		if urOK.Diagnostics.HasError() {
			t.Fatalf("unexpected update error: %#v", urOK.Diagnostics)
		}
	})

	t.Run("user_update_and_errors", func(t *testing.T) {
		res500, st := setupResourceWithClient(t, NewUserResource, client500)
		model := &UserResourceModel{
			ID:      types.StringValue("octocat"),
			Login:   types.StringValue("octocat"),
			Active:  types.BoolValue(true),
			Admin:   types.BoolValue(false),
			Machine: types.BoolValue(false),
			Token:   types.StringNull(),
		}
		var cr resource.CreateResponse
		cr.State = st
		res500.Create(ctx, resource.CreateRequest{Plan: makePlan(t, st, model)}, &cr)
		if !cr.Diagnostics.HasError() {
			t.Fatal("expected create error")
		}
		var ur resource.UpdateResponse
		ur.State = st
		res500.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, st, model)}, &ur)
		if !ur.Diagnostics.HasError() {
			t.Fatal("expected update error")
		}

		resOK, stOK := setupResourceWithClient(t, NewUserResource, clientOK)
		var urOK resource.UpdateResponse
		urOK.State = stOK
		resOK.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, stOK, model)}, &urOK)
		if urOK.Diagnostics.HasError() {
			t.Fatalf("unexpected update error: %#v", urOK.Diagnostics)
		}
	})

	t.Run("repo_update_and_errors", func(t *testing.T) {
		res500, st := setupResourceWithClient(t, NewRepoResource, client500)
		model := &RepoResourceModel{
			ID:            types.StringValue("org/repo"),
			Repository:    types.StringValue("org/repo"),
			Configuration: types.StringValue(".drone.yml"),
			Timeout:       types.Int64Value(30),
			Visibility:    types.StringValue("private"),
			CancelPulls:   types.BoolValue(false),
			CancelPush:    types.BoolValue(false),
			CancelRunning: types.BoolValue(false),
			IgnoreForks:   types.BoolValue(false),
			IgnorePulls:   types.BoolValue(false),
			Protected:     types.BoolValue(false),
			Trusted:       types.BoolValue(false),
		}
		var cr resource.CreateResponse
		cr.State = st
		res500.Create(ctx, resource.CreateRequest{Plan: makePlan(t, st, model)}, &cr)
		if !cr.Diagnostics.HasError() {
			t.Fatal("expected create error")
		}
		var ur resource.UpdateResponse
		ur.State = st
		res500.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, st, model)}, &ur)
		if !ur.Diagnostics.HasError() {
			t.Fatal("expected update error")
		}
		var dr resource.DeleteResponse
		res500.Delete(ctx, resource.DeleteRequest{State: makeState(t, st, model)}, &dr)
		if !dr.Diagnostics.HasError() {
			t.Fatal("expected delete error")
		}

		resOK, stOK := setupResourceWithClient(t, NewRepoResource, clientOK)
		var urOK resource.UpdateResponse
		urOK.State = stOK
		resOK.Update(ctx, resource.UpdateRequest{Plan: makePlan(t, stOK, model)}, &urOK)
		if urOK.Diagnostics.HasError() {
			t.Fatalf("unexpected update error: %#v", urOK.Diagnostics)
		}
	})
}
