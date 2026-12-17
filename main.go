// Command terraform-provider-asiakirjat manages the contents of an Asiakirjat
// instance (organizations, projects, access groups and grants) through its
// management API.
package main

// Registry docs in docs/, from the schema, examples/ and templates/.
//go:generate go tool tfplugindocs generate --provider-name asiakirjat

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"git.mmo.to/qwc-open/terraform-provider-asiakirjat/internal/provider"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run with support for debuggers such as delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/qwc-open/asiakirjat",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
