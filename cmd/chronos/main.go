// Command chronos is the Chronos server and CLI entry point.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/hambosto/chronos/internal/bootstrap"
)

func main() {
	if err := bootstrap.Run(context.Background(), nil, bootstrap.DefaultShutdownGrace); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
