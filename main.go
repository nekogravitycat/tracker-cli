// Command opj is a small OpenProject CLI for day-to-day work reporting.
package main

import (
	"os"

	"github.com/nekogravitycat/openproject-cli/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
