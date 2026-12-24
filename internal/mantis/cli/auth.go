package cli

import (
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"

	"github.com/spf13/cobra"

	mantis "github.com/nekogravitycat/tracker-cli/internal/mantis/api"
	"github.com/nekogravitycat/tracker-cli/internal/mantis/config"
)

func (a *app) loginCommand() *cobra.Command {
	var fromStdin bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Verify an API token and save it in the system credential store",
		Long: "Verify an API token and save it in the system credential store.\n\n" +
			"Create the token in Mantis under My Account > API Tokens.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			serverURL, err := config.URL(a.url)
			if err != nil {
				return err
			}
			token, err := kit.ReadToken(cmd.InOrStdin(), cmd.ErrOrStderr(),
				"API token for "+serverURL+" (input hidden): ", fromStdin, a.interactive())
			if err != nil {
				return err
			}
			user, err := mantis.NewClient(serverURL, token).Me(cmd.Context())
			if err != nil {
				return err
			}
			if err := config.Save(serverURL, token); err != nil {
				return err
			}
			fmt.Fprintf(human(cmd), "Logged in to %s as %s\n", serverURL, kit.Clean(user.Name))
			return nil
		},
	}
	cmd.Flags().BoolVar(&fromStdin, "token-stdin", false, "read the token from standard input")
	return cmd
}

func (a *app) logoutCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove the saved API token",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			serverURL, err := config.URL(a.url)
			if err != nil {
				return err
			}
			if err := config.Forget(serverURL); err != nil {
				return err
			}
			fmt.Fprintf(human(cmd), "Removed the saved token for %s\n", serverURL)
			return nil
		},
	}
}

func (a *app) whoamiCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Show the logged-in account and server version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := a.client()
			if err != nil {
				return err
			}
			user, err := client.Me(cmd.Context())
			if err != nil {
				return err
			}
			if a.asJSON {
				return kit.PrintJSON(cmd.OutOrStdout(), map[string]any{"user": user, "server_version": client.ServerVersion})
			}
			access := ""
			if user.AccessLevel != nil {
				access = " (" + user.AccessLevel.Name + ")"
			}
			fmt.Fprintf(human(cmd), "%s%s on MantisBT %s\n", kit.Clean(user.Name), access, client.ServerVersion)
			return nil
		},
	}
}
