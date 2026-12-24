package cli

import (
	"errors"
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/nekogravitycat/tracker-cli/internal/openproject/api"
	"github.com/nekogravitycat/tracker-cli/internal/openproject/config"
)

func (a *app) loginCmd() *cobra.Command {
	var insecure, tokenStdin bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Store the instance URL and your API token",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			host := a.URL
			if host == "" {
				host = os.Getenv(config.EnvHost)
			}
			if host == "" {
				if !a.interactive() {
					return errors.New("--url is required without a terminal")
				}
				fmt.Fprint(a.err, "OpenProject URL: ")
				var err error
				host, err = kit.Interruptible(func() (line string, err error) {
					_, err = fmt.Fscanln(a.in, &line)
					return line, err
				})
				if err != nil {
					return err
				}
			}
			host, err := config.NormalizeHost(host)
			if err != nil {
				return err
			}

			token, err := kit.ReadToken(a.in, a.err, "API token (input hidden): ", tokenStdin, a.interactive())
			if err != nil {
				return err
			}

			var me api.User
			if err := api.New(host, token).Get(cmd.Context(), "/users/me", &me); err != nil {
				return fmt.Errorf("verify token: %w", err)
			}
			if err := config.Save(host, token, insecure); err != nil {
				return err
			}
			fmt.Fprintf(a.out, "Logged in to %s as %s (#%d)\n", host, kit.Clean(me.Name), me.ID)
			return nil
		},
	}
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
			warning, err := config.Delete(a.URL)
			if err != nil {
				return err
			}
			if warning != "" {
				fmt.Fprintln(a.err, "Warning:", kit.Clean(warning))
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
			cred, err := config.Load(a.URL)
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
