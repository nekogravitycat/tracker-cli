package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"github.com/nekogravitycat/tracker-cli/internal/openproject/api"
)

var relationTypes = []string{
	"relates", "duplicates", "duplicated", "blocks", "blocked", "precedes",
	"follows", "includes", "partof", "requires", "required",
}

type relationRow struct {
	Type string `json:"type"`
	wpRef
}

// relations lists the relations of a work package, each read from its side. The
// server may store a relation in the opposite direction to how it was created.
func relations(ctx context.Context, c *api.Client, id int) ([]relationRow, error) {
	q := api.Query([]api.Filter{{Name: "involved", Operator: "=", Values: []string{strconv.Itoa(id)}}}, nil)
	all, err := api.List[api.Relation](ctx, c, "/relations", q)
	if err != nil {
		return nil, err
	}
	var rows []relationRow
	for _, r := range all {
		kind, other := r.Type, r.Links.To
		if other.ID() == id {
			kind, other = r.ReverseType, r.Links.From
		}
		rows = append(rows, relationRow{kind, wpRef{ID: other.ID(), Subject: other.Title}})
	}
	return rows, nil
}

func (a *app) wpRelateCmd() *cobra.Command {
	var kind string
	cmd := &cobra.Command{
		Use:     "relate <id> <other-id>",
		Short:   "Add a relation between two work packages",
		Example: "  opj wp relate 123 456\n  opj wp relate 123 456 -t follows",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := kit.ParseID(args[0])
			if err != nil {
				return err
			}
			otherID, err := kit.ParseID(args[1])
			if err != nil {
				return err
			}
			if !slices.Contains(relationTypes, kind) {
				return fmt.Errorf("unknown relation type %q, available: %s", kind, strings.Join(relationTypes, ", "))
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			w, err := getWP(ctx, c, id)
			if err != nil {
				return err
			}
			other, err := getWP(ctx, c, otherID)
			if err != nil {
				return err
			}
			// Two work packages can have only one relation, of any type, and the
			// server's conflict message does not say so.
			existing, err := relations(ctx, c, id)
			if err != nil {
				return err
			}
			for _, r := range existing {
				if r.ID == otherID {
					return fmt.Errorf("already related: #%d %s #%d", id, r.Type, otherID)
				}
			}
			if err := a.confirm(fmt.Sprintf("Relate #%d %s", id, w.Subject), []change{{kind, "", fmt.Sprintf("#%d %s", otherID, other.Subject)}}); err != nil {
				return err
			}
			body := map[string]any{"type": kind, "_links": map[string]any{"to": href("work_packages", otherID)}}
			if err := c.Do(ctx, http.MethodPost, fmt.Sprintf("/work_packages/%d/relations", id), body, nil); err != nil {
				return err
			}
			return a.print(map[string]any{"id": id, "type": kind, "other": otherID}, func(out io.Writer) {
				fmt.Fprintf(out, "Added: #%d %s #%d\n", id, kind, otherID)
			})
		},
	}
	cmd.Flags().StringVarP(&kind, "type", "t", "relates", "relation type: "+strings.Join(relationTypes, ", "))
	return cmd
}
