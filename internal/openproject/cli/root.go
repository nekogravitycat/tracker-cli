// Package cli implements the opj command tree.
package cli

import (
	"context"
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/nekogravitycat/tracker-cli/internal/openproject/api"
	"github.com/nekogravitycat/tracker-cli/internal/openproject/config"
)

type app struct {
	kit.Options

	in  io.Reader
	out io.Writer
	err io.Writer
	// interactive reports whether a person can answer a prompt.
	interactive func() bool
	now         func() time.Time
	client      func() (*api.Client, error)
}

func newApp() *app {
	a := &app{
		in:          os.Stdin,
		out:         os.Stdout,
		err:         os.Stderr,
		interactive: kit.Interactive,
		now:         time.Now,
	}
	a.client = func() (*api.Client, error) {
		cred, err := config.Load(a.URL)
		if err != nil {
			return nil, err
		}
		return api.New(cred.Host, cred.Token), nil
	}
	return a
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a := newApp()
	if err := a.root().ExecuteContext(ctx); err != nil {
		return kit.Report(a.err, err)
	}
	return 0
}

func (a *app) root() *cobra.Command {
	root := &cobra.Command{
		Use:           "opj",
		Short:         "Report work to OpenProject from the command line",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	a.Register(root, "OpenProject URL (overrides "+config.EnvHost+" and the config file)")
	root.SetOut(a.out)
	root.SetErr(a.err)
	root.AddCommand(a.loginCmd(), a.logoutCmd(), a.whoamiCmd(), a.wpCmd(), a.timeCmd(), a.attachCmd(), a.checkCmd())
	root.AddCommand(a.listNamesCmds()...)
	return root
}

// change is one line of a write preview.
type change struct {
	field    string
	old, new string
}

// confirm shows the changes and asks for approval.
func (a *app) confirm(title string, changes []change) error {
	preview := title
	for _, c := range changes {
		if c.old == "" {
			preview += fmt.Sprintf("\n  %s: %s", c.field, indent(c.new))
		} else {
			preview += fmt.Sprintf("\n  %s: %s -> %s", c.field, indent(c.old), indent(c.new))
		}
	}
	return kit.Confirm(a.in, a.err, preview, a.Yes, a.interactive())
}

func indent(s string) string {
	return strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n      ")
}

// print writes v as JSON with --json, and otherwise calls text.
func (a *app) print(v any, text func(w io.Writer)) error {
	if a.JSON {
		return kit.PrintJSON(a.out, v)
	}
	text(kit.CleanWriter(a.out))
	return nil
}

func (a *app) today() string { return a.now().Format(time.DateOnly) }

// parseDate accepts YYYY-MM-DD, "today" and "yesterday".
func (a *app) parseDate(s string) (string, error) {
	switch s {
	case "today":
		return a.today(), nil
	case "yesterday":
		return a.now().AddDate(0, 0, -1).Format(time.DateOnly), nil
	}
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return "", fmt.Errorf("invalid date %q, use YYYY-MM-DD, today or yesterday", s)
	}
	return s, nil
}

func invalid(msgs []string) error {
	if len(msgs) == 0 {
		return nil
	}
	return fmt.Errorf("rejected by OpenProject, nothing was changed: %s", strings.Join(msgs, "; "))
}
