// Package cli implements the mantis command tree.
package cli

import (
	"errors"
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"io"

	"github.com/spf13/cobra"

	mantis "github.com/nekogravitycat/tracker-cli/internal/mantis/api"
	"github.com/nekogravitycat/tracker-cli/internal/mantis/config"
)

// Exit codes.
const (
	exitOK = 0
	// exitError covers usage errors and failed requests.
	exitError = 1
	// exitNotConfirmed means a write was previewed but not sent.
	exitNotConfirmed = 2
)

var errNotConfirmed = errors.New("nothing was sent: re-run with --yes to apply")

type app struct {
	url    string
	asJSON bool
	yes    bool

	// interactive reports whether a person can be asked for confirmation.
	interactive func() bool
}

// Execute runs the command line and returns the process exit code.
func Execute() int {
	a := &app{interactive: kit.Interactive}
	root := a.rootCommand()
	if err := root.Execute(); err != nil {
		fmt.Fprintln(root.ErrOrStderr(), "error:", kit.Clean(err.Error()))
		if errors.Is(err, errNotConfirmed) {
			return exitNotConfirmed
		}
		return exitError
	}
	return exitOK
}

func (a *app) rootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "mantis",
		Short:         "Command-line client for MantisBT",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&a.url, "url", "", "Mantis base URL (overrides "+config.EnvURL+" and the config file)")
	root.PersistentFlags().BoolVar(&a.asJSON, "json", false, "print JSON")
	root.AddCommand(a.loginCommand(), a.logoutCommand(), a.whoamiCommand(), a.projectCommand(), a.issueCommand())
	return root
}

func (a *app) client() (*mantis.Client, error) {
	serverURL, err := config.URL(a.url)
	if err != nil {
		return nil, err
	}
	token, err := config.Token(serverURL)
	if err != nil {
		return nil, err
	}
	return mantis.NewClient(serverURL, token), nil
}

// addYes registers the confirmation flag on a command that writes to Mantis.
func (a *app) addYes(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&a.yes, "yes", false, "send without asking for confirmation")
}

// confirm shows what is about to be written and asks for approval. Without a
// terminal it only previews, so a script or agent cannot write by accident.
func (a *app) confirm(cmd *cobra.Command, preview string) error {
	if a.yes {
		return nil
	}
	w := cmd.ErrOrStderr()
	fmt.Fprintln(w, kit.Clean(preview))
	if !a.interactive() || !kit.Ask(cmd.InOrStdin(), w, "Send this to Mantis?") {
		return errNotConfirmed
	}
	return nil
}

// human is where human-readable output goes.
func human(cmd *cobra.Command) io.Writer { return kit.CleanWriter(cmd.OutOrStdout()) }
