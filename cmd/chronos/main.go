// Command chronos is the Chronos server entry point
// (the full CLI lands at M11.1; `migrate` is the M0.4
// subcommand — apply migrations and exit).
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/hambosto/chronos/internal/bootstrap"
)

func main() {
	ctx := context.Background()
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := bootstrap.Migrate(ctx); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	server, err := bootstrap.NewLoadedServer(ctx)
	if err == nil {
		err = bootstrap.Run(ctx, []bootstrap.Service{server}, server.Grace())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
