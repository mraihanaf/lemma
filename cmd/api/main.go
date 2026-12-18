// Command api serves the HTTP API or dumps its OpenAPI spec.
//
//	api serve
//	api openapi  > api/openapi.yaml
//	api features > FEATURES.md
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/raipod/lemma/internal/app"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: api serve | api openapi | api features")
	}
	switch args[0] {
	case "serve":
		return app.Run(context.Background())
	case "openapi":
		return app.DumpOpenAPI(os.Stdout)
	case "features":
		return app.DumpFeatures(os.Stdout)
	default:
		return fmt.Errorf("unknown command %q (want serve, openapi or features)", args[0])
	}
}
