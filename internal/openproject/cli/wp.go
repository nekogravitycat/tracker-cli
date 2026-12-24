package cli

import (
	"cmp"
	"context"
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nekogravitycat/tracker-cli/internal/openproject/api"
)

// wpRow is the compact form of a work package used in output.
type wpRow struct {
	ID      int    `json:"id"`
	Subject string `json:"subject"`
	Type    string `json:"type"`
	Status  string `json:"status"`
	Project string `json:"project"`
	Parent  int    `json:"parent,omitempty"`
	// Assignee is empty when nobody is assigned.
	Assignee string `json:"assignee,omitempty"`
	Start    string `json:"start,omitempty"`
	Due      string `json:"due,omitempty"`
	// Estimate is in hours.
	Estimate float64 `json:"estimate,omitzero"`
	Updated  string  `json:"updated"`
}

func row(w api.WorkPackage) wpRow {
	start, due := w.StartDate, w.DueDate
	if w.Date != "" {
		start, due = w.Date, w.Date
	}
	return wpRow{
		ID: w.ID, Subject: w.Subject, Type: w.Links.Type.Title, Status: w.Links.Status.Title,
		Project: w.Links.Project.Title, Parent: w.Links.Parent.ID(), Assignee: w.Links.Assignee.Title,
		Start: start, Due: due, Estimate: round2(isoHours(w.EstimatedTime)), Updated: w.UpdatedAt,
	}
}

func line(r wpRow) string {
	return fmt.Sprintf("#%-5d %-12s %-12s %10s..%-10s %s", r.ID, r.Status, r.Type, cmp.Or(r.Start, "-"), cmp.Or(r.Due, "-"), r.Subject)
}

func (a *app) printRows(wps []api.WorkPackage) error {
	rows := make([]wpRow, 0, len(wps))
	for _, w := range wps {
		rows = append(rows, row(w))
	}
	return a.print(rows, func(out io.Writer) {
		if len(rows) == 0 {
			fmt.Fprintln(out, "No work packages.")
		}
		for _, r := range rows {
			fmt.Fprintf(out, "%s  [%s]\n", line(r), r.Project)
		}
	})
}

// wpQuery holds the filter flags shared by list, search and tree.
type wpQuery struct {
	assignee string
	project  string
	status   string
}

func (q wpQuery) filters(ctx context.Context, c *api.Client) ([]api.Filter, error) {
	var f []api.Filter
	switch q.status {
	case "open":
		f = append(f, api.Filter{Name: "status", Operator: "o"})
	case "closed":
		f = append(f, api.Filter{Name: "status", Operator: "c"})
	case "all":
		f = append(f, api.Filter{Name: "status", Operator: "*"})
	default:
		s, err := findStatus(ctx, c, q.status)
		if err != nil {
			return nil, err
		}
		f = append(f, api.Filter{Name: "status", Operator: "=", Values: []string{strconv.Itoa(s.ID)}})
	}
	if q.assignee != "any" {
		f = append(f, api.Filter{Name: "assignee", Operator: "=", Values: []string{q.assignee}})
	}
	if q.project != "" {
		p, err := findNamed(ctx, c, "project", "/projects", q.project)
		if err != nil {
			return nil, err
		}
		f = append(f, api.Filter{Name: "project", Operator: "=", Values: []string{strconv.Itoa(p.ID)}})
	}
	return f, nil
}

func addQueryFlags(cmd *cobra.Command, q *wpQuery, assignee, status string) {
	cmd.Flags().StringVarP(&q.assignee, "assignee", "a", assignee, `"me", a user ID, or "any"`)
	cmd.Flags().StringVarP(&q.project, "project", "p", "", "project ID or name")
	cmd.Flags().StringVarP(&q.status, "status", "s", status, `"open", "closed", "all", or a status name`)
}

func queryWPs(ctx context.Context, c *api.Client, filters []api.Filter) ([]api.WorkPackage, error) {
	return api.List[api.WorkPackage](ctx, c, "/work_packages", api.Query(filters, [][2]string{{"updatedAt", "desc"}}))
}

func getWP(ctx context.Context, c *api.Client, id int) (api.WorkPackage, error) {
	var w api.WorkPackage
	err := c.Get(ctx, fmt.Sprintf("/work_packages/%d", id), &w)
	return w, err
}

func (a *app) wpCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "wp", Short: "Work packages"}
	cmd.AddCommand(a.wpListCmd(), a.wpSearchCmd(), a.wpTreeCmd(), a.wpShowCmd(), a.wpCreateCmd(), a.wpUpdateCmd(), a.wpCommentCmd(), a.wpRelateCmd())
	return cmd
}

// addLimitFlag registers --limit and returns a function that applies it.
func (a *app) addLimitFlag(cmd *cobra.Command) func([]api.WorkPackage) []api.WorkPackage {
	limit := cmd.Flags().Int("limit", 30, "maximum number of results, 0 for no limit")
	return func(wps []api.WorkPackage) []api.WorkPackage {
		if *limit <= 0 || len(wps) <= *limit {
			return wps
		}
		fmt.Fprintf(a.err, "showing the first %d; use --limit 0 for all\n", *limit)
		return wps[:*limit]
	}
}

func (a *app) wpListCmd() *cobra.Command {
	var q wpQuery
	var limit func([]api.WorkPackage) []api.WorkPackage
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List work packages (default: open ones assigned to you)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			f, err := q.filters(cmd.Context(), c)
			if err != nil {
				return err
			}
			wps, err := queryWPs(cmd.Context(), c, f)
			if err != nil {
				return err
			}
			return a.printRows(limit(wps))
		},
	}
	limit = a.addLimitFlag(cmd)
	addQueryFlags(cmd, &q, "me", "open")
	return cmd
}

func (a *app) wpSearchCmd() *cobra.Command {
	var q wpQuery
	var limit func([]api.WorkPackage) []api.WorkPackage
	cmd := &cobra.Command{
		Use:   "search <words>...",
		Short: "Search work packages by subject or ID, anyone's and in any status",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			f, err := q.filters(cmd.Context(), c)
			if err != nil {
				return err
			}
			f = append(f, api.Filter{Name: "subjectOrId", Operator: "**", Values: []string{strings.Join(args, " ")}})
			wps, err := queryWPs(cmd.Context(), c, f)
			if err != nil {
				return err
			}
			return a.printRows(limit(wps))
		},
	}
	limit = a.addLimitFlag(cmd)
	addQueryFlags(cmd, &q, "any", "all")
	return cmd
}

type treeNode struct {
	wpRow
	// Context marks an ancestor shown only to place a match.
	Context  bool        `json:"context,omitempty"`
	Children []*treeNode `json:"children,omitempty"`
}

// buildTree nests work packages under their parents. matched holds the IDs that
// satisfied the query, the rest are ancestors.
func buildTree(wps []api.WorkPackage, matched map[int]bool) []*treeNode {
	nodes := map[int]*treeNode{}
	for _, w := range wps {
		nodes[w.ID] = &treeNode{wpRow: row(w), Context: !matched[w.ID]}
	}
	var roots []*treeNode
	for _, n := range nodes {
		if p, ok := nodes[n.Parent]; ok {
			p.Children = append(p.Children, n)
		} else {
			roots = append(roots, n)
		}
	}
	byID := func(x, y *treeNode) int { return cmp.Compare(x.ID, y.ID) }
	for _, n := range nodes {
		slices.SortFunc(n.Children, byID)
	}
	slices.SortFunc(roots, func(x, y *treeNode) int {
		return cmp.Or(cmp.Compare(x.Project, y.Project), byID(x, y))
	})
	return roots
}

func writeTree(w io.Writer, nodes []*treeNode, depth int) {
	for _, n := range nodes {
		mark := ""
		if n.Context {
			mark = "  (parent only)"
		}
		fmt.Fprintf(w, "%s%s%s\n", strings.Repeat("  ", depth+1), line(n.wpRow), mark)
		writeTree(w, n.Children, depth+1)
	}
}

func (a *app) wpTreeCmd() *cobra.Command {
	var q wpQuery
	cmd := &cobra.Command{
		Use:   "tree",
		Short: "Show work packages nested under their parents, grouped by project",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			c, err := a.client()
			if err != nil {
				return err
			}
			f, err := q.filters(ctx, c)
			if err != nil {
				return err
			}
			wps, err := queryWPs(ctx, c, f)
			if err != nil {
				return err
			}
			matched, have := map[int]bool{}, map[int]bool{}
			for _, w := range wps {
				matched[w.ID], have[w.ID] = true, true
			}
			// Fetch missing ancestors level by level. A parent we may not see is
			// requested once and then left out.
			for level := wps; ; {
				var missing []string
				for _, w := range level {
					if p := w.Links.Parent.ID(); p != 0 && !have[p] {
						have[p] = true
						missing = append(missing, strconv.Itoa(p))
					}
				}
				if len(missing) == 0 {
					break
				}
				level, err = queryWPs(ctx, c, []api.Filter{
					{Name: "id", Operator: "=", Values: missing},
					{Name: "status", Operator: "*"},
				})
				if err != nil {
					return err
				}
				wps = append(wps, level...)
			}
			roots := buildTree(wps, matched)
			return a.print(roots, func(w io.Writer) {
				project := ""
				for _, r := range roots {
					if r.Project != project {
						project = r.Project
						fmt.Fprintln(w, project)
					}
					writeTree(w, []*treeNode{r}, 0)
				}
			})
		},
	}
	addQueryFlags(cmd, &q, "me", "open")
	return cmd
}

type commentRow struct {
	At   string `json:"at"`
	By   string `json:"by"`
	Text string `json:"text"`
}

func (a *app) wpShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <id>",
		Short: "Show one work package with its relations, comments and attachments",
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
			w, err := getWP(ctx, c, id)
			if err != nil {
				return err
			}
			acts, err := api.List[api.Activity](ctx, c, fmt.Sprintf("/work_packages/%d/activities", id), nil)
			if err != nil {
				return err
			}
			files, err := api.List[api.Attachment](ctx, c, fmt.Sprintf("/work_packages/%d/attachments", id), nil)
			if err != nil {
				return err
			}
			rels, err := relations(ctx, c, id)
			if err != nil {
				return err
			}
			// Activity links carry no names, so resolve each author once.
			names := map[int]string{}
			var comments []commentRow
			for _, x := range acts {
				if x.Comment.Raw == "" {
					continue
				}
				by := x.Links.User.Title
				if uid := x.Links.User.ID(); by == "" {
					if _, ok := names[uid]; !ok {
						var u api.User
						if err := c.Get(ctx, fmt.Sprintf("/users/%d", uid), &u); err != nil {
							u.Name = "user #" + strconv.Itoa(uid)
						}
						names[uid] = u.Name
					}
					by = names[uid]
				}
				comments = append(comments, commentRow{At: x.CreatedAt, By: by, Text: x.Comment.Raw})
			}
			v := struct {
				wpRow
				Description string           `json:"description,omitempty"`
				Children    []wpRef          `json:"children,omitempty"`
				Relations   []relationRow    `json:"relations,omitempty"`
				Comments    []commentRow     `json:"comments,omitempty"`
				Attachments []api.Attachment `json:"attachments,omitempty"`
			}{wpRow: row(w), Description: w.Description.Raw, Relations: rels, Comments: comments, Attachments: files}
			for _, ch := range w.Links.Children {
				v.Children = append(v.Children, wpRef{ID: ch.ID(), Subject: ch.Title})
			}
			return a.print(v, func(out io.Writer) {
				fmt.Fprintf(out, "#%d %s\n", v.ID, v.Subject)
				fmt.Fprintf(out, "%s | %s | %s\n", v.Project, v.Type, v.Status)
				fmt.Fprintf(out, "Assignee: %s  Start: %s  Due: %s\n", cmp.Or(v.Assignee, "-"), cmp.Or(v.Start, "-"), cmp.Or(v.Due, "-"))
				if v.Estimate != 0 {
					fmt.Fprintf(out, "Estimate: %.2fh\n", v.Estimate)
				}
				if p := w.Links.Parent; p.Href != "" {
					fmt.Fprintf(out, "Parent: #%d %s\n", p.ID(), p.Title)
				}
				for _, ch := range v.Children {
					fmt.Fprintf(out, "Child: #%d %s\n", ch.ID, ch.Subject)
				}
				for _, r := range v.Relations {
					fmt.Fprintf(out, "Relation: %s #%d %s\n", r.Type, r.ID, r.Subject)
				}
				if v.Description != "" {
					fmt.Fprintf(out, "\n%s\n", v.Description)
				}
				for _, cm := range v.Comments {
					fmt.Fprintf(out, "\n-- %s, %s\n%s\n", cm.By, cm.At, cm.Text)
				}
				for _, f := range v.Attachments {
					fmt.Fprintf(out, "\nAttachment %d: %s (%d bytes)", f.ID, f.FileName, f.FileSize)
				}
				if len(v.Attachments) > 0 {
					fmt.Fprintln(out)
				}
			})
		},
	}
}

type wpRef struct {
	ID      int    `json:"id"`
	Subject string `json:"subject"`
}

func href(kind string, id int) map[string]string {
	return map[string]string{"href": fmt.Sprintf("/api/v3/%s/%d", kind, id)}
}

func (a *app) addWPFieldFlags(cmd *cobra.Command) {
	cmd.Flags().StringP("status", "s", "", "status ID or name")
	cmd.Flags().String("start", "", "start date (YYYY-MM-DD, today, yesterday, or none to leave it empty)")
	cmd.Flags().String("due", "", "finish date (YYYY-MM-DD, today, yesterday, or none to leave it empty)")
	cmd.Flags().String("estimate", "", "estimated work: 8, 1h30m or 45m, or none to leave it empty")
	cmd.Flags().StringP("description", "d", "", "description in markdown, replaces the old one")
	cmd.Flags().StringP("description-file", "F", "", `read the description from a file, "-" for stdin`)
	cmd.MarkFlagsMutuallyExclusive("description", "description-file")
}

// Statuses that imply a date. Both the English defaults and the localized
// workflow names are listed.
var (
	startedStatuses  = []string{"In progress", "研發中"}
	finishedStatuses = []string{"Closed", "已完成"}
)

func named(status string, list []string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.EqualFold(s, status) })
}

// autoDate returns the date field to fill when moving to a status, or "".
// Existing dates are never overwritten. Parents and milestones are skipped
// because their dates are derived or use another field.
func autoDate(status string, w api.WorkPackage) string {
	if len(w.Links.Children) > 0 || strings.EqualFold(w.Links.Type.Title, "Milestone") {
		return ""
	}
	switch {
	case named(status, startedStatuses) && w.StartDate == "":
		return "startDate"
	case named(status, finishedStatuses) && w.DueDate == "":
		return "dueDate"
	}
	return ""
}

// maxEstimate is in hours. It only catches typing errors.
const maxEstimate = 10000

// wpFields turns the field flags into a request body and its preview. cur is the
// zero value when creating.
func (a *app) wpFields(cmd *cobra.Command, c *api.Client, cur api.WorkPackage, body, links map[string]any) ([]change, error) {
	var changes []change
	var status string
	if cmd.Flags().Changed("status") {
		q, _ := cmd.Flags().GetString("status")
		s, err := findStatus(cmd.Context(), c, q)
		if err != nil {
			return nil, err
		}
		status = s.Name
		links["status"] = href("statuses", s.ID)
		changes = append(changes, change{"status", cur.Links.Status.Title, s.Name})
	}
	for _, d := range []struct{ flag, field, old string }{
		{"start", "startDate", cur.StartDate},
		{"due", "dueDate", cur.DueDate},
	} {
		if !cmd.Flags().Changed(d.flag) {
			continue
		}
		v, _ := cmd.Flags().GetString(d.flag)
		if v == "none" {
			// A nil value clears the date and also counts as set for autoDate.
			body[d.field] = nil
			changes = append(changes, change{d.flag + " date", d.old, v})
			continue
		}
		v, err := a.parseDate(v)
		if err != nil {
			return nil, err
		}
		body[d.field] = v
		changes = append(changes, change{d.flag + " date", d.old, v})
	}
	if field := autoDate(status, cur); field != "" {
		if _, set := body[field]; !set {
			today := a.today()
			body[field] = today
			label := map[string]string{"startDate": "start date", "dueDate": "due date"}[field]
			changes = append(changes, change{label + " (auto)", "", today})
		}
	}
	if cmd.Flags().Changed("estimate") {
		v, _ := cmd.Flags().GetString("estimate")
		old := ""
		if h := row(cur).Estimate; h != 0 {
			old = fmt.Sprintf("%.2fh", h)
		}
		if v == "none" {
			body["estimatedTime"] = nil
		} else {
			m, err := parseHours(v, maxEstimate)
			if err != nil {
				return nil, err
			}
			body["estimatedTime"] = isoDuration(m)
			v = fmt.Sprintf("%.2fh", float64(m)/60)
		}
		changes = append(changes, change{"estimate", old, v})
	}
	text, ok, err := kit.Text(cmd, a.in, "description", "description-file")
	if err != nil {
		return nil, err
	}
	if ok {
		body["description"] = map[string]string{"raw": text}
		changes = append(changes, change{"description", cur.Description.Raw, text})
	}
	return changes, nil
}

func (a *app) wpCreateCmd() *cobra.Command {
	var parent, project, typeName, assignee string
	cmd := &cobra.Command{
		Use:   "create <subject>",
		Short: "Create a work package, usually under a parent",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if parent == "" && project == "" {
				return fmt.Errorf("--parent or --project is required")
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			links := map[string]any{}
			body := map[string]any{"subject": args[0]}
			changes := []change{{"subject", "", args[0]}}

			var pr api.Named
			if project != "" {
				if pr, err = findNamed(ctx, c, "project", "/projects", project); err != nil {
					return err
				}
			}
			if parent != "" {
				id, err := kit.ParseID(parent)
				if err != nil {
					return err
				}
				p, err := getWP(ctx, c, id)
				if err != nil {
					return fmt.Errorf("parent: %w", err)
				}
				if pr.ID == 0 {
					pr = api.Named{ID: p.Links.Project.ID(), Name: p.Links.Project.Title}
				}
				links["parent"] = href("work_packages", id)
				changes = append(changes, change{"parent", "", fmt.Sprintf("#%d %s", p.ID, p.Subject)})
			}
			links["project"] = href("projects", pr.ID)
			changes = append(changes, change{"project", "", pr.Name})

			t, err := findNamed(ctx, c, "type", "/types", typeName)
			if err != nil {
				return err
			}
			links["type"] = href("types", t.ID)
			changes = append(changes, change{"type", "", t.Name})

			uid := 0
			switch assignee {
			case "none":
			case "me":
				var me api.User
				if err := c.Get(ctx, "/users/me", &me); err != nil {
					return err
				}
				uid = me.ID
				changes = append(changes, change{"assignee", "", me.Name})
			default:
				if uid, err = kit.ParseID(assignee); err != nil {
					return err
				}
				changes = append(changes, change{"assignee", "", "user #" + assignee})
			}
			if uid != 0 {
				links["assignee"] = href("users", uid)
			}

			var cur api.WorkPackage
			cur.Links.Type.Title = t.Name
			more, err := a.wpFields(cmd, c, cur, body, links)
			if err != nil {
				return err
			}
			changes = append(changes, more...)
			body["_links"] = links

			msgs, _, err := c.Form(ctx, "/work_packages/form", body)
			if err != nil {
				return err
			}
			if err := invalid(msgs); err != nil {
				return err
			}
			if err := a.confirm("Create work package", changes); err != nil {
				return err
			}
			var w api.WorkPackage
			if err := c.Do(ctx, http.MethodPost, "/work_packages", body, &w); err != nil {
				return err
			}
			return a.print(row(w), func(out io.Writer) { fmt.Fprintln(out, "Created", line(row(w))) })
		},
	}
	cmd.Flags().StringVar(&parent, "parent", "", "parent work package ID")
	cmd.Flags().StringVarP(&project, "project", "p", "", "project ID or name (default: the parent's)")
	cmd.Flags().StringVarP(&typeName, "type", "t", "Task", "type ID or name")
	cmd.Flags().StringVarP(&assignee, "assignee", "a", "me", `"me", a user ID, or "none"`)
	a.addWPFieldFlags(cmd)
	return cmd
}

// assigneeNote says whose work package w is, and stands out when it is a
// colleague's.
func assigneeNote(ctx context.Context, c *api.Client, w api.WorkPackage) (string, error) {
	who := w.Links.Assignee
	if who.Href == "" {
		return "unassigned", nil
	}
	var me api.User
	if err := c.Get(ctx, "/users/me", &me); err != nil {
		return "", err
	}
	note := "assignee: " + who.Title
	if who.ID() != me.ID {
		note += ", NOT YOU"
	}
	return note, nil
}

func (a *app) wpUpdateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "Change status, dates, estimate, subject or description",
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
			cur, err := getWP(ctx, c, id)
			if err != nil {
				return err
			}
			// The lock version makes the server reject the write if someone else
			// changed the work package after this read.
			body := map[string]any{"lockVersion": cur.LockVersion}
			links := map[string]any{}
			changes, err := a.wpFields(cmd, c, cur, body, links)
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("subject") {
				s, _ := cmd.Flags().GetString("subject")
				body["subject"] = s
				changes = append(changes, change{"subject", cur.Subject, s})
			}
			if len(changes) == 0 {
				return fmt.Errorf("nothing to update")
			}
			if len(links) > 0 {
				body["_links"] = links
			}
			path := fmt.Sprintf("/work_packages/%d", id)
			msgs, _, err := c.Form(ctx, path+"/form", body)
			if err != nil {
				return err
			}
			if err := invalid(msgs); err != nil {
				return err
			}
			owner, err := assigneeNote(ctx, c, cur)
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Update #%d %s (%s)", id, cur.Subject, owner), changes); err != nil {
				return err
			}
			var w api.WorkPackage
			if err := c.Do(ctx, http.MethodPatch, path, body, &w); err != nil {
				return err
			}
			return a.print(row(w), func(out io.Writer) { fmt.Fprintln(out, "Updated", line(row(w))) })
		},
	}
	a.addWPFieldFlags(cmd)
	cmd.Flags().String("subject", "", "new subject")
	return cmd
}

func (a *app) wpCommentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "comment <id>",
		Short: "Add a comment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := kit.ParseID(args[0])
			if err != nil {
				return err
			}
			text, _, err := kit.Text(cmd, a.in, "message", "file")
			if err != nil {
				return err
			}
			if strings.TrimSpace(text) == "" {
				return fmt.Errorf("comment is empty, use --message or --file")
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			w, err := getWP(ctx, c, id)
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Comment on #%d %s", id, w.Subject), []change{{"comment", "", text}}); err != nil {
				return err
			}
			body := map[string]any{"comment": map[string]string{"raw": text}}
			if err := c.Do(ctx, http.MethodPost, fmt.Sprintf("/work_packages/%d/activities", id), body, nil); err != nil {
				return err
			}
			return a.print(map[string]any{"commented": id}, func(out io.Writer) { fmt.Fprintf(out, "Commented on #%d\n", id) })
		},
	}
	cmd.Flags().StringP("message", "m", "", "comment in markdown")
	cmd.Flags().StringP("file", "F", "", `read the comment from a file, "-" for stdin`)
	cmd.MarkFlagsMutuallyExclusive("message", "file")
	return cmd
}
