package cli

import (
	"context"
	"errors"
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	mantis "github.com/nekogravitycat/tracker-cli/internal/mantis/api"
)

func (a *app) issueCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "issue", Short: "Read and change issues"}
	cmd.AddCommand(
		a.issueListCommand(), a.issueGetCommand(), a.issueDownloadCommand(),
		a.issueNoteCommand(), a.issueUpdateCommand(), a.issueCreateCommand(), a.issueAttachCommand(),
	)
	return cmd
}

type listQuery struct {
	options    mantis.ListOptions
	statuses   []string
	unresolved bool
	search     string
	limit      int
}

const pageSize = 50

// collectIssues pages through the server and applies the filters the REST API
// does not offer (status and text search).
func collectIssues(ctx context.Context, client *mantis.Client, q listQuery) ([]mantis.Issue, error) {
	opt := q.options
	opt.PageSize = pageSize
	if q.search == "" {
		opt.Fields = []string{"id", "summary", "status", "project", "handler", "priority", "severity", "updated_at"}
	}
	found := []mantis.Issue{}
	seen := map[int]bool{}
	for opt.Page = 1; ; opt.Page++ {
		page, err := client.Issues(ctx, opt)
		if err != nil {
			return nil, err
		}
		fresh := 0
		for _, issue := range page {
			if seen[issue.ID] {
				continue
			}
			seen[issue.ID] = true
			fresh++
			if !matches(issue, q) {
				continue
			}
			found = append(found, issue)
			if q.limit > 0 && len(found) == q.limit {
				return found, nil
			}
		}
		// A page with nothing new also ends the loop, in case a server repeats
		// the last page instead of returning an empty one.
		if len(page) < pageSize || fresh == 0 {
			return found, nil
		}
	}
}

func matches(issue mantis.Issue, q listQuery) bool {
	status := ""
	if issue.Status != nil {
		status = issue.Status.Name
	}
	if q.unresolved && (status == "resolved" || status == "closed") {
		return false
	}
	if len(q.statuses) > 0 && !slices.ContainsFunc(q.statuses, func(s string) bool { return strings.EqualFold(s, status) }) {
		return false
	}
	if q.search == "" {
		return true
	}
	texts := []string{issue.Summary, issue.Description, issue.StepsToReproduce, issue.AdditionalInformation}
	for _, n := range issue.Notes {
		texts = append(texts, n.Text)
	}
	needle := strings.ToLower(q.search)
	return slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(strings.ToLower(t), needle) })
}

func (a *app) issueListCommand() *cobra.Command {
	var q listQuery
	var project string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List or search issues",
		Example: "  mantis issue list --filter assigned\n" +
			"  mantis issue list --project \"My Project\" --unresolved\n" +
			"  mantis issue list --search timeout --limit 0",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := a.client()
			if err != nil {
				return err
			}
			if project != "" {
				if q.options.ProjectID, err = resolveProject(cmd.Context(), client, project); err != nil {
					return err
				}
			}
			issues, err := collectIssues(cmd.Context(), client, q)
			if err != nil {
				return err
			}
			if a.asJSON {
				return kit.PrintJSON(cmd.OutOrStdout(), issues)
			}
			for _, i := range issues {
				fmt.Fprintf(human(cmd), "%7d  %-12s %-14s %s  [%s]\n",
					i.ID, name(i.Status), kit.Clean(name(i.Handler)), kit.Clean(i.Summary), kit.Clean(name(i.Project)))
			}
			if len(issues) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "no matching issues")
			} else if len(issues) == q.limit {
				fmt.Fprintf(cmd.ErrOrStderr(), "showing the first %d; use --limit 0 for all\n", q.limit)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&project, "project", "", "project name or ID")
	f.StringVar(&q.options.Filter, "filter", "", "server filter: assigned (to me, unresolved), reported, monitored, unassigned, or a saved filter ID")
	f.StringSliceVar(&q.statuses, "status", nil, "keep only these statuses (e.g. new,assigned)")
	f.BoolVar(&q.unresolved, "unresolved", false, "hide resolved and closed issues")
	f.StringVar(&q.search, "search", "", "keep issues whose text or notes contain this (scans page by page)")
	f.IntVar(&q.limit, "limit", 30, "maximum number of results, 0 for no limit")
	return cmd
}

func (a *app) issueGetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "get <id>",
		Short: "Show one issue with its notes and attachment list",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := kit.ParseID(args[0])
			if err != nil {
				return err
			}
			client, err := a.client()
			if err != nil {
				return err
			}
			issue, err := client.Issue(cmd.Context(), id)
			if err != nil {
				return err
			}
			if a.asJSON {
				return kit.PrintJSON(cmd.OutOrStdout(), issue)
			}
			printIssue(cmd.OutOrStdout(), issue)
			return nil
		},
	}
}

func name(r *mantis.Ref) string {
	if r == nil {
		return "-"
	}
	return r.Name
}

func printIssue(w io.Writer, i *mantis.Issue) {
	p := func(format string, args ...any) { fmt.Fprint(w, kit.Clean(fmt.Sprintf(format, args...))) }
	p("#%d %s\n", i.ID, i.Summary)
	p("project: %s / %s\n", name(i.Project), name(i.Category))
	p("status: %s (%s)  priority: %s  severity: %s\n", name(i.Status), name(i.Resolution), name(i.Priority), name(i.Severity))
	p("reporter: %s  handler: %s\n", name(i.Reporter), name(i.Handler))
	p("created: %s  updated: %s\n", i.CreatedAt, i.UpdatedAt)
	for _, s := range []struct{ title, text string }{
		{"Description", i.Description},
		{"Steps to reproduce", i.StepsToReproduce},
		{"Additional information", i.AdditionalInformation},
	} {
		if s.text != "" {
			p("\n## %s\n%s\n", s.title, s.text)
		}
	}
	printAttachments := func(list []mantis.Attachment) {
		for _, f := range list {
			p("  [file %d] %s (%d bytes)\n", f.ID, f.Filename, f.Size)
		}
	}
	if len(i.Attachments) > 0 {
		p("\n## Attachments\n")
		printAttachments(i.Attachments)
	}
	for _, n := range i.Notes {
		private := ""
		if name(n.ViewState) == "private" {
			private = " (private)"
		}
		p("\n## Note %d by %s at %s%s\n%s\n", n.ID, name(n.Reporter), n.CreatedAt, private, n.Text)
		printAttachments(n.Attachments)
	}
}

// changes collects the field flags shared by 'update' and 'create'.
type changes struct {
	status, resolution, priority, severity, assign string
}

func (c *changes) register(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVar(&c.priority, "priority", "", "priority name (e.g. normal, high)")
	f.StringVar(&c.severity, "severity", "", "severity name (e.g. minor, major)")
	f.StringVar(&c.assign, "assign", "", "username of the handler")
}

// apply adds the non-empty values to a request body and describes them.
func (c *changes) apply(body map[string]any) []string {
	var lines []string
	for _, field := range []struct{ key, value string }{
		{"status", c.status}, {"resolution", c.resolution}, {"priority", c.priority},
		{"severity", c.severity}, {"handler", c.assign},
	} {
		if field.value != "" {
			body[field.key] = mantis.Ref{Name: field.value}
			lines = append(lines, fmt.Sprintf("  %s: %s", field.key, field.value))
		}
	}
	return lines
}

func (a *app) issueUpdateCommand() *cobra.Command {
	var c changes
	cmd := &cobra.Command{
		Use:     "update <id>",
		Short:   "Change status, assignee, resolution, priority or severity",
		Example: "  mantis issue update 123 --status resolved --resolution fixed",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := kit.ParseID(args[0])
			if err != nil {
				return err
			}
			body := map[string]any{}
			lines := c.apply(body)
			if len(lines) == 0 {
				return errors.New("nothing to change: give at least one of --status, --resolution, --assign, --priority, --severity")
			}
			client, err := a.client()
			if err != nil {
				return err
			}
			issue, err := client.Issue(cmd.Context(), id)
			if err != nil {
				return err
			}
			preview := fmt.Sprintf("Update #%d %s\n  (now: status %s, handler %s)\n%s",
				id, issue.Summary, name(issue.Status), name(issue.Handler), strings.Join(lines, "\n"))
			if err := a.confirm(cmd, preview); err != nil {
				return err
			}
			if err := client.UpdateIssue(cmd.Context(), id, body); err != nil {
				return err
			}
			// Mantis can ignore a field the user may not change, so report the
			// state it ended up in rather than the state that was requested.
			after, err := client.Issue(cmd.Context(), id)
			if err != nil {
				return fmt.Errorf("the update was sent, but reading it back failed: %w", err)
			}
			if a.asJSON {
				return kit.PrintJSON(cmd.OutOrStdout(), after)
			}
			fmt.Fprintf(human(cmd), "#%d is now: status %s (%s), handler %s, priority %s, severity %s\n",
				id, name(after.Status), name(after.Resolution), kit.Clean(name(after.Handler)), name(after.Priority), name(after.Severity))
			return nil
		},
	}
	cmd.Flags().StringVar(&c.status, "status", "", "status name (e.g. assigned, resolved, closed)")
	cmd.Flags().StringVar(&c.resolution, "resolution", "", "resolution name (e.g. fixed, \"not fixable\")")
	c.register(cmd)
	a.addYes(cmd)
	return cmd
}

func (a *app) issueCreateCommand() *cobra.Command {
	var (
		c                           changes
		project, category, summary  string
		description, descriptionSrc string
		steps                       string
		attach                      []string
	)
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Report a new issue",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			text, err := readText(cmd, "description", description, descriptionSrc)
			if err != nil {
				return err
			}
			if project == "" || category == "" || strings.TrimSpace(summary) == "" || text == "" {
				return errors.New("--project, --category, --summary and a description are required")
			}
			files, listing, err := readUploads(attach)
			if err != nil {
				return err
			}
			client, err := a.client()
			if err != nil {
				return err
			}
			projectID, err := resolveProject(cmd.Context(), client, project)
			if err != nil {
				return err
			}
			body := map[string]any{
				"project":     mantis.Ref{ID: projectID},
				"category":    mantis.Ref{Name: category},
				"summary":     summary,
				"description": text,
				// The server reads this key without checking that it exists.
				"custom_fields": []any{},
			}
			lines := c.apply(body)
			if steps != "" {
				body["steps_to_reproduce"] = steps
				lines = append(lines, "  steps to reproduce:\n"+steps)
			}
			if len(files) > 0 {
				body["files"] = files
			}
			preview := fmt.Sprintf("Create an issue in %s / %s\n  summary: %s\n  description:\n%s\n%s%s",
				project, category, summary, text, strings.Join(lines, "\n"), listing)
			if err := a.confirm(cmd, preview); err != nil {
				return err
			}
			issue, err := client.CreateIssue(cmd.Context(), body)
			if err != nil {
				return err
			}
			if a.asJSON {
				return kit.PrintJSON(cmd.OutOrStdout(), issue)
			}
			fmt.Fprintf(human(cmd), "Created #%d\n", issue.ID)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&project, "project", "", "project name or ID (required)")
	f.StringVar(&category, "category", "", "category name (required)")
	f.StringVar(&summary, "summary", "", "one-line summary (required)")
	f.StringVar(&description, "description", "", "description text")
	f.StringVar(&descriptionSrc, "description-file", "", "read the description from a file, or - for stdin")
	f.StringVar(&steps, "steps", "", "steps to reproduce")
	f.StringArrayVar(&attach, "attach", nil, "file to attach (repeatable)")
	c.register(cmd)
	a.addYes(cmd)
	return cmd
}
