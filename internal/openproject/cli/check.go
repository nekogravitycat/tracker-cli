package cli

import (
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/nekogravitycat/tracker-cli/internal/openproject/api"
)

type finding struct {
	wpRow
	Problems []string `json:"problems"`
}

type checkOptions struct {
	now time.Time
	// staleDays is how long an in-progress item may go without an update.
	staleDays int
	// sinceDays limits the closed items that are checked.
	sinceDays int
}

// inspect returns the reporting gaps of one work package.
func inspect(w api.WorkPackage, closed bool, o checkOptions) []string {
	// A parent's dates and activity come from its children.
	if len(w.Links.Children) > 0 {
		return nil
	}
	r := row(w)
	today := o.now.Format(time.DateOnly)
	updated, err := time.Parse(time.RFC3339, w.UpdatedAt)
	age := 0
	if err == nil {
		age = int(o.now.Sub(updated).Hours() / 24)
	}
	var p []string
	if closed {
		if age <= o.sinceDays && named(r.Status, finishedStatuses) && r.Due == "" {
			p = append(p, "closed without a due date")
		}
		return p
	}
	if r.Due != "" && r.Due < today {
		p = append(p, "overdue")
	}
	if named(r.Status, startedStatuses) {
		if r.Start == "" {
			p = append(p, "in progress without a start date")
		}
		if age > o.staleDays {
			p = append(p, fmt.Sprintf("in progress but not updated for %d days", age))
		}
	}
	return p
}

func (a *app) checkCmd() *cobra.Command {
	var o checkOptions
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Find reporting gaps in your work packages",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			c, err := a.client()
			if err != nil {
				return err
			}
			all, err := statuses(ctx, c)
			if err != nil {
				return err
			}
			var closed []string
			for _, s := range all {
				if s.IsClosed {
					closed = append(closed, s.Name)
				}
			}
			wps, err := queryWPs(ctx, c, []api.Filter{
				{Name: "assignee", Operator: "=", Values: []string{"me"}},
				{Name: "status", Operator: "*"},
			})
			if err != nil {
				return err
			}
			o.now = a.now()
			found := []finding{}
			for _, w := range wps {
				if p := inspect(w, slices.Contains(closed, w.Links.Status.Title), o); len(p) > 0 {
					found = append(found, finding{wpRow: row(w), Problems: p})
				}
			}
			return a.print(found, func(out io.Writer) {
				if len(found) == 0 {
					fmt.Fprintln(out, "No problems found.")
				}
				for _, f := range found {
					fmt.Fprintln(out, line(f.wpRow))
					for _, p := range f.Problems {
						fmt.Fprintln(out, "       -", p)
					}
				}
			})
		},
	}
	cmd.Flags().IntVar(&o.staleDays, "stale-days", 14, "days without update before an in-progress item is reported")
	cmd.Flags().IntVar(&o.sinceDays, "since-days", 90, "check closed items updated within this many days")
	return cmd
}
