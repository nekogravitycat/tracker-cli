package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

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
			var token string
			if fromStdin {
				line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				if err != nil && line == "" {
					return err
				}
				token = line
			} else {
				if !term.IsTerminal(int(os.Stdin.Fd())) {
					return errors.New("no terminal to type the token into: use --token-stdin")
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "API token for %s (input hidden): ", serverURL)
				data, err := term.ReadPassword(int(os.Stdin.Fd()))
				fmt.Fprintln(cmd.ErrOrStderr())
				if err != nil {
					return err
				}
				token = string(data)
			}
			token = strings.TrimSpace(token)
			if token == "" {
				return errors.New("empty token")
			}
			user, err := mantis.NewClient(serverURL, token).Me(cmd.Context())
			if err != nil {
				return err
			}
			if err := config.Save(serverURL, token); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Logged in to %s as %s\n", serverURL, clean(user.Name))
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
			fmt.Fprintf(cmd.OutOrStdout(), "Removed the saved token for %s\n", serverURL)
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
				return printJSON(cmd.OutOrStdout(), map[string]any{"user": user, "server_version": client.ServerVersion})
			}
			access := ""
			if user.AccessLevel != nil {
				access = " (" + user.AccessLevel.Name + ")"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s%s on MantisBT %s\n", clean(user.Name), access, client.ServerVersion)
			return nil
		},
	}
}
