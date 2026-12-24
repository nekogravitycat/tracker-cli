package cli

import (
	"context"
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	mantis "github.com/nekogravitycat/tracker-cli/internal/mantis/api"
)

func (a *app) projectCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "project", Short: "Inspect projects"}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List projects and their categories",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := a.client()
			if err != nil {
				return err
			}
			projects, err := client.Projects(cmd.Context())
			if err != nil {
				return err
			}
			if a.asJSON {
				return kit.PrintJSON(cmd.OutOrStdout(), projects)
			}
			for _, p := range projects {
				names := make([]string, len(p.Categories))
				for i, c := range p.Categories {
					names[i] = c.Name
				}
				fmt.Fprintf(human(cmd), "%4d  %s  [%s]\n", p.ID, kit.Clean(p.Name), kit.Clean(strings.Join(names, ", ")))
			}
			return nil
		},
	})
	return cmd
}

// resolveProject accepts a project ID or an exact, case-insensitive name.
func resolveProject(ctx context.Context, client *mantis.Client, value string) (int, error) {
	if id, err := strconv.Atoi(value); err == nil && id > 0 {
		return id, nil
	}
	projects, err := client.Projects(ctx)
	if err != nil {
		return 0, err
	}
	for _, p := range projects {
		if strings.EqualFold(p.Name, value) {
			return p.ID, nil
		}
	}
	return 0, fmt.Errorf("unknown project %q: see 'mantis project list'", value)
}
