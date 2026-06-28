// Package main is the plugin binary entrypoint. Terraform invokes this
// via the plugin protocol; the framework's providerserver handles the
// gRPC handshake.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/ian-cq/terraform-provider-firefly-iii/internal/provider"
)

// version is populated at build time via -ldflags
// "-X main.version=0.1.0". The default keeps `go run` builds usable.
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "set to true to run the provider with support for debuggers like delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		// Self-hosted registry served from
		// https://terraform.quanianitis.com (origin: gs://quanianitis-
		// terraform-provider). The address embedded here must match
		// what users put in `required_providers.<name>.source`.
		Address: "terraform.quanianitis.com/ian-cq/firefly-iii",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
