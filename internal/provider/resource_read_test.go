package drone

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestResourceReadMissingHandling(t *testing.T) {
	tests := []struct {
		name     string
		resource *schema.Resource
		readFn   func(context.Context, *schema.ResourceData, interface{}) diag.Diagnostics
		id       string
		attrs    map[string]interface{}
		mismatch string
	}{
		{
			name:     "drone_cron",
			resource: resourceCron(),
			readFn:   resourceCronRead,
			id:       "1",
			attrs: map[string]interface{}{
				"repository": "octocat/hello-world",
				"name":       "nightly",
			},
			mismatch: `{"id": 1, "name": "other"}`,
		},
		{
			name:     "drone_orgsecret",
			resource: resourceOrgSecret(),
			readFn:   resourceOrgSecretRead,
			id:       "octocat/token",
			attrs:    map[string]interface{}{},
			mismatch: `{"name": "other"}`,
		},
		{
			name:     "drone_repo",
			resource: resourceRepo(),
			readFn:   resourceRepoRead,
			id:       "octocat/hello-world",
			attrs:    map[string]interface{}{},
			mismatch: `{"namespace": "other", "name": "repo"}`,
		},
		{
			name:     "drone_secret",
			resource: resourceSecret(),
			readFn:   resourceSecretRead,
			id:       "octocat/hello-world/token",
			attrs:    map[string]interface{}{},
			mismatch: `{"name": "other"}`,
		},
		{
			name:     "drone_template",
			resource: resourceTemplate(),
			readFn:   resourceTemplateRead,
			id:       "octocat/build.yaml",
			attrs:    map[string]interface{}{},
			mismatch: `{"name": "other.yaml"}`,
		},
		{
			name:     "drone_user",
			resource: resourceUser(),
			readFn:   resourceUserRead,
			id:       "octocat",
			attrs:    map[string]interface{}{},
			mismatch: `{"login": "other"}`,
		},
	}

	cases := []struct {
		name        string
		statusCode  int
		useMismatch bool
		wantErr     bool
		wantCleared bool
	}{
		{
			name:        "not_found_clears_id",
			statusCode:  http.StatusNotFound,
			wantErr:     false,
			wantCleared: true,
		},
		{
			name:        "mismatch_clears_id",
			statusCode:  http.StatusOK,
			useMismatch: true,
			wantErr:     false,
			wantCleared: true,
		},
		{
			name:        "server_error_returns_error",
			statusCode:  http.StatusInternalServerError,
			wantErr:     true,
			wantCleared: false,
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

				client := drone.NewClient(srv.URL, srv.Client())
				data := tc.resource.TestResourceData()
				data.SetId(tc.id)
				for k, v := range tc.attrs {
					if err := data.Set(k, v); err != nil {
						t.Fatalf("failed setting %s: %v", k, err)
					}
				}

				diags := tc.readFn(context.Background(), data, client)
				if diags.HasError() != c.wantErr {
					t.Fatalf("HasError() = %v, want %v (diags: %#v)", diags.HasError(), c.wantErr, diags)
				}
				if c.wantCleared && data.Id() != "" {
					t.Fatalf("expected ID to be cleared, got %q", data.Id())
				}
				if !c.wantCleared && data.Id() != tc.id {
					t.Fatalf("expected ID %q to be preserved, got %q", tc.id, data.Id())
				}
			})
		}
	}
}
