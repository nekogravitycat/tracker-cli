package cli

import (
	"context"
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"io"

	"github.com/spf13/cobra"

	"github.com/nekogravitycat/tracker-cli/internal/openproject/api"
)

func statuses(ctx context.Context, c *api.Client) ([]api.Status, error) {
	return api.List[api.Status](ctx, c, "/statuses", nil)
}

func findStatus(ctx context.Context, c *api.Client, query string) (api.Status, error) {
	all, err := statuses(ctx, c)
	if err != nil {
		return api.Status{}, err
	}
	return kit.Match("status", query, all, func(s api.Status) (int, string) { return s.ID, s.Name })
}

func findNamed(ctx context.Context, c *api.Client, kind, path, query string) (api.Named, error) {
	all, err := api.List[api.Named](ctx, c, path, nil)
	if err != nil {
		return api.Named{}, err
	}
	return kit.Match(kind, query, all, func(n api.Named) (int, string) { return n.ID, n.Name })
}

func (a *app) listNamesCmds() []*cobra.Command {
	names := func(use, short, path string) *cobra.Command {
		return &cobra.Command{
			Use:   use,
			Short: short,
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				c, err := a.client()
				if err != nil {
					return err
				}
				all, err := api.List[api.Named](cmd.Context(), c, path, nil)
				if err != nil {
					return err
				}
				return a.print(all, func(w io.Writer) {
					for _, n := range all {
						fmt.Fprintf(w, "%4d  %s\n", n.ID, n.Name)
					}
				})
			},
		}
	}
	return []*cobra.Command{
		names("projects", "List projects", "/projects"),
		names("types", "List work package types", "/types"),
		names("statuses", "List work package statuses", "/statuses"),
	}
}
