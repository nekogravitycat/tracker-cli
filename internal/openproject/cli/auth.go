package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/nekogravitycat/tracker-cli/internal/openproject/api"
	"github.com/nekogravitycat/tracker-cli/internal/openproject/config"
)

func (a *app) loginCmd() *cobra.Command {
	var host string
	var insecure, tokenStdin bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Store the instance URL and your API token",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if host == "" {
				host = os.Getenv(config.EnvHost)
			}
			if host == "" {
				if !a.interactive() {
					return errors.New("--host is required without a terminal")
				}
				fmt.Fprint(a.err, "OpenProject URL: ")
				if _, err := fmt.Fscanln(a.in, &host); err != nil {
					return err
				}
			}
			host, err := config.NormalizeHost(host)
			if err != nil {
				return err
			}

			var raw []byte
			switch {
			case tokenStdin:
				raw, err = io.ReadAll(a.in)
			case a.interactive():
				fmt.Fprint(a.err, "API token (input hidden): ")
				raw, err = term.ReadPassword(int(os.Stdin.Fd()))
				fmt.Fprintln(a.err)
			default:
				return errors.New("no terminal to ask for the token, use --token-stdin")
			}
			if err != nil {
				return err
			}
			token := strings.TrimSpace(string(raw))
			if token == "" {
				return errors.New("token is empty")
			}

			var me api.User
			if err := api.New(host, token).Get(cmd.Context(), "/users/me", &me); err != nil {
				return fmt.Errorf("verify token: %w", err)
			}
			if err := config.Save(host, token, insecure); err != nil {
				return err
			}
			fmt.Fprintf(a.out, "Logged in to %s as %s (#%d)\n", host, me.Name, me.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&host, "host", "", "instance URL")
	cmd.Flags().BoolVar(&tokenStdin, "token-stdin", false, "read the token from stdin")
	cmd.Flags().BoolVar(&insecure, "insecure-storage", false, "store the token in a plain-text file instead of the OS keychain")
	return cmd
}

func (a *app) logoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove the stored token",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if err := config.Delete(); err != nil {
				return err
			}
			fmt.Fprintln(a.out, "Logged out")
			return nil
		},
	}
}

func (a *app) whoamiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Show the current user and instance",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cred, err := config.Load()
			if err != nil {
				return err
			}
			var me api.User
			if err := api.New(cred.Host, cred.Token).Get(cmd.Context(), "/users/me", &me); err != nil {
				return err
			}
			v := map[string]any{"id": me.ID, "name": me.Name, "host": cred.Host, "tokenSource": cred.Source}
			return a.print(v, func(w io.Writer) {
				fmt.Fprintf(w, "%s (#%d) on %s, token from %s\n", me.Name, me.ID, cred.Host, cred.Source)
			})
		},
	}
}
