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

func TestResourceReadMissingHandling(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name      string
		newRes    func() resource.Resource
		newState  func() interface{}
		mismatch  string
		configure func(resource.Resource, drone.Client)
	}{
		{
			name:   "drone_cron",
			newRes: NewCronResource,
			newState: func() interface{} {
				return CronResourceModel{
					ID:         types.StringValue("1"),
					Repository: types.StringValue("octocat/hello-world"),
					Name:       types.StringValue("nightly"),
					Event:      types.StringValue("push"),
					Branch:     types.StringValue("master"),
					Expr:       types.StringValue("@monthly"),
					Disabled:   types.BoolValue(false),
				}
			},
			mismatch: `{"id": 1, "name": "other"}`,
			configure: func(r resource.Resource, c drone.Client) {
				r.(*CronResource).client = c
			},
		},
		{
			name:   "drone_orgsecret",
			newRes: NewOrgSecretResource,
			newState: func() interface{} {
				return OrgSecretResourceModel{
					ID:                     types.StringValue("octocat/token"),
					Namespace:              types.StringValue("octocat"),
					Name:                   types.StringValue("token"),
					Value:                  types.StringValue("secret"),
					AllowOnPullRequest:     types.BoolValue(false),
					AllowPushOnPullRequest: types.BoolValue(false),
				}
			},
			mismatch: `{"name": "other"}`,
			configure: func(r resource.Resource, c drone.Client) {
				r.(*OrgSecretResource).client = c
			},
		},
		{
			name:   "drone_repo",
			newRes: NewRepoResource,
			newState: func() interface{} {
				return RepoResourceModel{
					ID:            types.StringValue("octocat/hello-world"),
					Repository:    types.StringValue("octocat/hello-world"),
					Configuration: types.StringValue(".drone.yml"),
					Timeout:       types.Int64Value(60),
					Visibility:    types.StringValue("private"),
					CancelPulls:   types.BoolValue(false),
					CancelPush:    types.BoolValue(false),
					CancelRunning: types.BoolValue(false),
					IgnoreForks:   types.BoolValue(false),
					IgnorePulls:   types.BoolValue(false),
					Protected:     types.BoolValue(false),
					Trusted:       types.BoolValue(false),
				}
			},
			mismatch: `{"namespace": "other", "name": "repo"}`,
			configure: func(r resource.Resource, c drone.Client) {
				r.(*RepoResource).client = c
			},
		},
		{
			name:   "drone_secret",
			newRes: NewSecretResource,
			newState: func() interface{} {
				return SecretResourceModel{
					ID:                     types.StringValue("octocat/hello-world/token"),
					Repository:             types.StringValue("octocat/hello-world"),
					Name:                   types.StringValue("token"),
					Value:                  types.StringValue("secret"),
					AllowOnPullRequest:     types.BoolValue(false),
					AllowPushOnPullRequest: types.BoolValue(false),
				}
			},
			mismatch: `{"name": "other"}`,
			configure: func(r resource.Resource, c drone.Client) {
				r.(*SecretResource).client = c
			},
		},
		{
			name:   "drone_template",
			newRes: NewTemplateResource,
			newState: func() interface{} {
				return TemplateResourceModel{
					ID:        types.StringValue("octocat/build.yaml"),
					Namespace: types.StringValue("octocat"),
					Name:      types.StringValue("build.yaml"),
					Data:      types.StringValue("kind: pipeline"),
				}
			},
			mismatch: `{"name": "other.yaml"}`,
			configure: func(r resource.Resource, c drone.Client) {
				r.(*TemplateResource).client = c
			},
		},
		{
			name:   "drone_user",
			newRes: NewUserResource,
			newState: func() interface{} {
				return UserResourceModel{
					ID:      types.StringValue("octocat"),
					Login:   types.StringValue("octocat"),
					Active:  types.BoolValue(true),
					Admin:   types.BoolValue(false),
					Machine: types.BoolValue(false),
					Token:   types.StringValue("tok"),
				}
			},
			mismatch: `{"login": "other"}`,
			configure: func(r resource.Resource, c drone.Client) {
				r.(*UserResource).client = c
			},
		},
	}

	cases := []struct {
		name        string
		statusCode  int
		useMismatch bool
		wantErr     bool
		wantRemoved bool
	}{
		{
			name:        "not_found_removes_resource",
			statusCode:  http.StatusNotFound,
			wantErr:     false,
			wantRemoved: true,
		},
		{
			name:        "mismatch_removes_resource",
			statusCode:  http.StatusOK,
			useMismatch: true,
			wantErr:     false,
			wantRemoved: true,
		},
		{
			name:        "server_error_returns_error",
			statusCode:  http.StatusInternalServerError,
			wantErr:     true,
			wantRemoved: false,
		},
	}

	for _, tc := range tests {
		for _, c := range cases {
			t.Run(tc.name+"/"+c.name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(c.statusCode)
					if c.useMismatch {
						_, _ = w.Write([]byte(tc.mismatch))
					} else {
						_, _ = w.Write([]byte(`{"message":"error"}`))
					}
				}))
				defer srv.Close()

				res := tc.newRes()
				tc.configure(res, drone.NewClient(srv.URL, srv.Client()))

				var schemaResp resource.SchemaResponse
				res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
				if schemaResp.Diagnostics.HasError() {
					t.Fatalf("unexpected schema diagnostics: %#v", schemaResp.Diagnostics)
				}

				state := tfsdk.State{Schema: schemaResp.Schema}
				model := tc.newState()
				switch m := model.(type) {
				case CronResourceModel:
					if diags := state.Set(ctx, &m); diags.HasError() {
						t.Fatalf("failed to set state: %#v", diags)
					}
				case OrgSecretResourceModel:
					if diags := state.Set(ctx, &m); diags.HasError() {
						t.Fatalf("failed to set state: %#v", diags)
					}
				case RepoResourceModel:
					if diags := state.Set(ctx, &m); diags.HasError() {
						t.Fatalf("failed to set state: %#v", diags)
					}
				case SecretResourceModel:
					if diags := state.Set(ctx, &m); diags.HasError() {
						t.Fatalf("failed to set state: %#v", diags)
					}
				case TemplateResourceModel:
					if diags := state.Set(ctx, &m); diags.HasError() {
						t.Fatalf("failed to set state: %#v", diags)
					}
				case UserResourceModel:
					if diags := state.Set(ctx, &m); diags.HasError() {
						t.Fatalf("failed to set state: %#v", diags)
					}
				default:
					t.Fatalf("unexpected model type %T", m)
				}

				req := resource.ReadRequest{State: state}
				resp := resource.ReadResponse{State: state}

				res.Read(ctx, req, &resp)

				if resp.Diagnostics.HasError() != c.wantErr {
					t.Fatalf("HasError() = %v, want %v (diags: %#v)", resp.Diagnostics.HasError(), c.wantErr, resp.Diagnostics)
				}
				if c.wantRemoved && !resp.State.Raw.IsNull() {
					t.Fatalf("expected resource to be removed from state, got %v", resp.State.Raw)
				}
				if !c.wantRemoved && resp.State.Raw.IsNull() {
					t.Fatalf("expected resource state to be preserved, got null")
				}
			})
		}
	}
}
