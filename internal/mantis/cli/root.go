// Package cli implements the mantis command tree.
package cli

import (
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/nekogravitycat/tracker-cli/internal/kit"
	mantis "github.com/nekogravitycat/tracker-cli/internal/mantis/api"
	"github.com/nekogravitycat/tracker-cli/internal/mantis/config"
)

type app struct {
	kit.Options

	// interactive reports whether a person can be asked for confirmation.
	interactive func() bool
}

// Execute runs the command line and returns the process exit code.
func Execute() int {
	a := &app{interactive: kit.Interactive}
	if err := a.rootCommand().Execute(); err != nil {
		return kit.Report(os.Stderr, err)
	}
	return 0
}

func (a *app) rootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "mantis",
		Short:         "Command-line client for MantisBT",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	a.Register(root, "Mantis base URL (overrides "+config.EnvURL+" and the config file)")
	root.AddCommand(a.loginCommand(), a.logoutCommand(), a.whoamiCommand(), a.projectCommand(), a.issueCommand(), a.attachCommand())
	return root
}

func (a *app) client() (*mantis.Client, error) {
	serverURL, err := config.URL(a.URL)
	if err != nil {
		return nil, err
	}
	token, err := config.Token(serverURL)
	if err != nil {
		return nil, err
	}
	return mantis.NewClient(serverURL, token), nil
}

func (a *app) confirm(cmd *cobra.Command, preview string) error {
	return kit.Confirm(cmd.InOrStdin(), cmd.ErrOrStderr(), preview, a.Yes, a.interactive())
}

// human is where human-readable output goes.
func human(cmd *cobra.Command) io.Writer { return kit.CleanWriter(cmd.OutOrStdout()) }
