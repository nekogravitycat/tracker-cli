package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/nekogravitycat/tracker-cli/internal/openproject/api"
)

// parseHours accepts decimal hours ("1.5") or a Go duration ("1h30m", "45m")
// and returns whole minutes, up to limit hours.
func parseHours(s string, limit int) (int, error) {
	var minutes float64
	if h, err := strconv.ParseFloat(s, 64); err == nil {
		minutes = h * 60
	} else {
		d, err := time.ParseDuration(s)
		if err != nil {
			return 0, fmt.Errorf("invalid duration %q, use 1.5, 1h30m or 45m", s)
		}
		minutes = d.Minutes()
	}
	m := math.Round(minutes)
	if !(m >= 1 && m <= float64(limit*60)) {
		return 0, fmt.Errorf("duration %q must be between 1 minute and %d hours", s, limit)
	}
	return int(m), nil
}

func isoDuration(minutes int) string {
	return fmt.Sprintf("PT%dH%dM", minutes/60, minutes%60)
}

var isoPattern = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// isoHours converts the server's ISO 8601 duration to hours.
func isoHours(s string) float64 {
	m := isoPattern.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	n := func(i int) float64 { v, _ := strconv.Atoi(m[i]); return float64(v) }
	return n(1)*24 + n(2) + n(3)/60 + n(4)/3600
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

type timeRow struct {
	ID          int     `json:"id"`
	Date        string  `json:"date"`
	Hours       float64 `json:"hours"`
	Activity    string  `json:"activity,omitempty"`
	WorkPackage int     `json:"workPackage,omitempty"`
	Subject     string  `json:"subject,omitempty"`
	Comment     string  `json:"comment,omitempty"`
}

func timeRowOf(e api.TimeEntry) timeRow {
	return timeRow{
		ID: e.ID, Date: e.SpentOn, Hours: round2(isoHours(e.Hours)),
		Activity: e.Links.Activity.Title, WorkPackage: e.Links.Entity.ID(), Subject: e.Links.Entity.Title,
		Comment: e.Comment.Raw,
	}
}

func timeLine(r timeRow) string {
	s := fmt.Sprintf("%-6d %s %5.2fh  #%d %s", r.ID, r.Date, r.Hours, r.WorkPackage, r.Subject)
	if r.Activity != "" {
		s += " (" + r.Activity + ")"
	}
	if r.Comment != "" {
		s += "\n         " + strings.ReplaceAll(r.Comment, "\n", "\n         ")
	}
	return s
}

func (a *app) timeCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "time", Short: "Time entries"}
	cmd.AddCommand(a.timeListCmd(), a.timeAddCmd(), a.timeEditCmd(), a.timeRmCmd())
	return cmd
}

func (a *app) timeListCmd() *cobra.Command {
	var from, to, date string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List your time entries (default: this week) with daily totals",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if date != "" {
				from, to = date, date
			}
			now := a.now()
			if from == "" {
				// Weeks start on Monday.
				from = now.AddDate(0, 0, -((int(now.Weekday()) + 6) % 7)).Format(time.DateOnly)
			}
			from, err := a.parseDate(from)
			if err != nil {
				return err
			}
			to, err := a.parseDate(cmp.Or(to, "today"))
			if err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			q := api.Query([]api.Filter{
				{Name: "user_id", Operator: "=", Values: []string{"me"}},
				{Name: "spent_on", Operator: "<>d", Values: []string{from, to}},
			}, [][2]string{{"spent_on", "asc"}})
			entries, err := api.List[api.TimeEntry](cmd.Context(), c, "/time_entries", q)
			if err != nil {
				return err
			}
			v := struct {
				From    string             `json:"from"`
				To      string             `json:"to"`
				Total   float64            `json:"total"`
				Days    map[string]float64 `json:"days"`
				Entries []timeRow          `json:"entries"`
			}{From: from, To: to, Days: map[string]float64{}, Entries: []timeRow{}}
			for _, e := range entries {
				r := timeRowOf(e)
				v.Entries = append(v.Entries, r)
				v.Days[r.Date] = round2(v.Days[r.Date] + r.Hours)
				v.Total = round2(v.Total + r.Hours)
			}
			return a.print(v, func(w io.Writer) {
				for i, r := range v.Entries {
					fmt.Fprintln(w, timeLine(r))
					if i == len(v.Entries)-1 || v.Entries[i+1].Date != r.Date {
						fmt.Fprintf(w, "       %s total %.2fh\n", r.Date, v.Days[r.Date])
					}
				}
				fmt.Fprintf(w, "%s..%s: %.2fh\n", v.From, v.To, v.Total)
			})
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "first day (default: Monday)")
	cmd.Flags().StringVar(&to, "to", "", "last day (default: today)")
	cmd.Flags().StringVar(&date, "date", "", "a single day")
	cmd.MarkFlagsMutuallyExclusive("date", "from")
	cmd.MarkFlagsMutuallyExclusive("date", "to")
	return cmd
}

func addTimeFlags(cmd *cobra.Command) {
	cmd.Flags().StringP("hours", "H", "", "time spent: 1.5, 1h30m or 45m")
	cmd.Flags().String("date", "", "day it was spent (YYYY-MM-DD, today, yesterday)")
	cmd.Flags().StringP("comment", "m", "", "what was done")
	cmd.Flags().String("activity", "", "activity ID or name")
}

// timeFields fills the request body from the flags that were given.
func (a *app) timeFields(cmd *cobra.Command, cur timeRow, body map[string]any) ([]change, error) {
	var changes []change
	if cmd.Flags().Changed("hours") {
		s, _ := cmd.Flags().GetString("hours")
		m, err := parseHours(s, 24)
		if err != nil {
			return nil, err
		}
		old := ""
		if cur.ID != 0 {
			old = fmt.Sprintf("%.2fh", cur.Hours)
		}
		body["hours"] = isoDuration(m)
		changes = append(changes, change{"hours", old, fmt.Sprintf("%.2fh", float64(m)/60)})
	}
	if cmd.Flags().Changed("date") {
		s, _ := cmd.Flags().GetString("date")
		d, err := a.parseDate(s)
		if err != nil {
			return nil, err
		}
		body["spentOn"] = d
		changes = append(changes, change{"date", cur.Date, d})
	}
	if cmd.Flags().Changed("comment") {
		s, _ := cmd.Flags().GetString("comment")
		body["comment"] = map[string]string{"raw": s}
		changes = append(changes, change{"comment", cur.Comment, s})
	}
	return changes, nil
}

// activity resolves --activity against the values the server allows for this
// entry. They differ per project, so they come from the form schema.
func activity(query string, schema json.RawMessage) (api.Named, error) {
	var s struct {
		Activity struct {
			Embedded struct {
				AllowedValues []api.Named `json:"allowedValues"`
			} `json:"_embedded"`
		} `json:"activity"`
	}
	if err := json.Unmarshal(schema, &s); err != nil {
		return api.Named{}, fmt.Errorf("read activities: %w", err)
	}
	return kit.Match("activity", query, s.Activity.Embedded.AllowedValues, func(n api.Named) (int, string) { return n.ID, n.Name })
}

// validateTime runs the server-side check, adding the activity link first when
// --activity was given.
func (a *app) validateTime(cmd *cobra.Command, c *api.Client, path string, body map[string]any, cur timeRow) ([]change, error) {
	msgs, schema, err := c.Form(cmd.Context(), path, body)
	if err != nil {
		return nil, err
	}
	var changes []change
	if cmd.Flags().Changed("activity") {
		q, _ := cmd.Flags().GetString("activity")
		act, err := activity(q, schema)
		if err != nil {
			return nil, err
		}
		links, _ := body["_links"].(map[string]any)
		if links == nil {
			links = map[string]any{}
			body["_links"] = links
		}
		links["activity"] = href("time_entries/activities", act.ID)
		changes = append(changes, change{"activity", cur.Activity, act.Name})
		if msgs, _, err = c.Form(cmd.Context(), path, body); err != nil {
			return nil, err
		}
	}
	return changes, invalid(msgs)
}

func (a *app) timeAddCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add <work-package-id>",
		Short: "Log time on a work package",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := kit.ParseID(args[0])
			if err != nil {
				return err
			}
			if !cmd.Flags().Changed("hours") {
				return fmt.Errorf("--hours is required")
			}
			body := map[string]any{
				"spentOn": a.today(),
				"_links":  map[string]any{"entity": href("work_packages", id)},
			}
			changes, err := a.timeFields(cmd, timeRow{}, body)
			if err != nil {
				return err
			}
			if !cmd.Flags().Changed("date") {
				changes = append(changes, change{"date", "", a.today()})
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			w, err := getWP(ctx, c, id)
			if err != nil {
				return err
			}
			more, err := a.validateTime(cmd, c, "/time_entries/form", body, timeRow{})
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Log time on #%d %s", id, w.Subject), append(changes, more...)); err != nil {
				return err
			}
			var e api.TimeEntry
			if err := c.Do(ctx, http.MethodPost, "/time_entries", body, &e); err != nil {
				return err
			}
			return a.print(timeRowOf(e), func(out io.Writer) { fmt.Fprintln(out, "Logged", timeLine(timeRowOf(e))) })
		},
	}
	addTimeFlags(cmd)
	return cmd
}

func (a *app) timeEditCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "edit <entry-id>",
		Short: "Change a time entry",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := kit.ParseID(args[0])
			if err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			path := fmt.Sprintf("/time_entries/%d", id)
			var old api.TimeEntry
			if err := c.Get(ctx, path, &old); err != nil {
				return err
			}
			cur := timeRowOf(old)
			body := map[string]any{}
			changes, err := a.timeFields(cmd, cur, body)
			if err != nil {
				return err
			}
			if len(changes) == 0 && !cmd.Flags().Changed("activity") {
				return fmt.Errorf("nothing to update")
			}
			more, err := a.validateTime(cmd, c, path+"/form", body, cur)
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Edit time entry %d on #%d %s", id, cur.WorkPackage, cur.Subject), append(changes, more...)); err != nil {
				return err
			}
			var e api.TimeEntry
			if err := c.Do(ctx, http.MethodPatch, path, body, &e); err != nil {
				return err
			}
			return a.print(timeRowOf(e), func(out io.Writer) { fmt.Fprintln(out, "Updated", timeLine(timeRowOf(e))) })
		},
	}
	addTimeFlags(cmd)
	return cmd
}

func (a *app) timeRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <entry-id>",
		Short: "Delete a time entry",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := kit.ParseID(args[0])
			if err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			path := fmt.Sprintf("/time_entries/%d", id)
			var e api.TimeEntry
			if err := c.Get(ctx, path, &e); err != nil {
				return err
			}
			if err := a.confirm("Permanently delete time entry", []change{{"entry", "", timeLine(timeRowOf(e))}}); err != nil {
				return err
			}
			if err := c.Do(ctx, http.MethodDelete, path, nil, nil); err != nil {
				return err
			}
			return a.print(map[string]any{"deleted": id}, func(out io.Writer) { fmt.Fprintf(out, "Deleted time entry %d\n", id) })
		},
	}
}
