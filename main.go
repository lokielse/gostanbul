// Command gostanbul renders Go coverprofiles as an Istanbul-style static HTML report.
package main

import (
	"fmt"
	"os"

	"github.com/lokielse/gostanbul/internal/cli"
)

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "gostanbul: %v\n", err)
		os.Exit(1)
	}
	os.Exit(cli.Run(os.Args[1:], cwd, os.Stdout, os.Stderr))
}
