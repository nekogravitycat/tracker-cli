// Command mantis is a command-line client for the MantisBT REST API.
package main

import (
	"os"

	"github.com/nekogravitycat/tracker-cli/internal/mantis/cli"
)

func main() {
	os.Exit(cli.Execute())
}
