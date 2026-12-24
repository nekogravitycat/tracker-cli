// Command opj is a small OpenProject CLI for day-to-day work reporting.
package main

import (
	"os"

	"github.com/nekogravitycat/tracker-cli/internal/openproject/cli"
)

func main() {
	os.Exit(cli.Execute())
}
