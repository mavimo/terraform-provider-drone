package drone

import (
	"context"
	"os"
	"testing"

	"github.com/drone/drone-go/drone"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"golang.org/x/oauth2"
)

var (
	testDroneUser                  = os.Getenv("DRONE_USER")
	testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
		"drone": providerserver.NewProtocol6WithError(New("test")()),
	}
)

func testAccDroneClient() drone.Client {
	config := new(oauth2.Config)
	auther := config.Client(context.Background(), &oauth2.Token{
		AccessToken: os.Getenv("DRONE_TOKEN"),
	})
	return drone.NewClient(os.Getenv("DRONE_SERVER"), auther)
}

func testAccPreCheck(t *testing.T) {
	if v := os.Getenv("DRONE_SERVER"); v == "" {
		t.Fatal("DRONE_SERVER must be set for acceptance tests")
	}
	if v := os.Getenv("DRONE_TOKEN"); v == "" {
		t.Fatal("DRONE_TOKEN must be set for acceptance tests")
	}
	if v := os.Getenv("DRONE_USER"); v == "" {
		t.Fatal("DRONE_USER must be set for acceptance tests")
	}
}
