// Package cli implements the opj command tree.
package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/nekogravitycat/tracker-cli/internal/openproject/api"
	"github.com/nekogravitycat/tracker-cli/internal/openproject/config"
)

// Exit codes are part of the interface that scripts and agents rely on.
const (
	exitError        = 1
	exitNotConfirmed = 3
)

var errNotConfirmed = errors.New("not confirmed, nothing was changed")

type app struct {
	json bool
	yes  bool

	in  io.Reader
	out io.Writer
	err io.Writer
	// interactive reports whether a person can answer a prompt.
	interactive func() bool
	now         func() time.Time
	client      func() (*api.Client, error)
}

func newApp() *app {
	return &app{
		in:          os.Stdin,
		out:         os.Stdout,
		err:         os.Stderr,
		interactive: func() bool { return term.IsTerminal(int(os.Stdin.Fd())) },
		now:         time.Now,
		client: func() (*api.Client, error) {
			cred, err := config.Load()
			if err != nil {
				return nil, err
			}
			return api.New(cred.Host, cred.Token), nil
		},
	}
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a := newApp()
	err := a.root().ExecuteContext(ctx)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errNotConfirmed):
		fmt.Fprintln(a.err, err)
		return exitNotConfirmed
	default:
		fmt.Fprintln(a.err, "Error:", err)
		return exitError
	}
}

func (a *app) root() *cobra.Command {
	root := &cobra.Command{
		Use:           "opj",
		Short:         "Report work to OpenProject from the command line",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().BoolVar(&a.json, "json", false, "print JSON")
	root.PersistentFlags().BoolVarP(&a.yes, "yes", "y", false, "write without asking for confirmation")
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

// confirm prints what is about to be written and asks for approval. Without a
// terminal it refuses unless --yes was given.
func (a *app) confirm(title string, changes []change) error {
	fmt.Fprintln(a.err, title)
	for _, c := range changes {
		switch {
		case c.old == "":
			fmt.Fprintf(a.err, "  %s: %s\n", c.field, indent(c.new))
		default:
			fmt.Fprintf(a.err, "  %s: %s -> %s\n", c.field, indent(c.old), indent(c.new))
		}
	}
	if a.yes {
		return nil
	}
	if !a.interactive() {
		fmt.Fprintln(a.err, "Re-run with --yes to apply.")
		return errNotConfirmed
	}
	fmt.Fprint(a.err, "Apply? [y/N] ")
	line, err := bufio.NewReader(a.in).ReadString('\n')
	if err != nil {
		return errNotConfirmed
	}
	if s := strings.ToLower(strings.TrimSpace(line)); s != "y" && s != "yes" {
		return errNotConfirmed
	}
	return nil
}

func indent(s string) string {
	return strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n      ")
}

// print writes v as JSON with --json, and otherwise calls text.
func (a *app) print(v any, text func(w io.Writer)) error {
	if a.json {
		enc := json.NewEncoder(a.out)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(v)
	}
	text(a.out)
	return nil
}

// readText returns the value of a text flag or the content of its file flag.
// ok is false when neither was given.
func (a *app) readText(cmd *cobra.Command, flag, fileFlag string) (string, bool, error) {
	if cmd.Flags().Changed(fileFlag) {
		p, _ := cmd.Flags().GetString(fileFlag)
		var b []byte
		var err error
		if p == "-" {
			b, err = io.ReadAll(a.in)
		} else {
			b, err = os.ReadFile(p)
		}
		return strings.TrimRight(string(b), "\r\n"), true, err
	}
	if cmd.Flags().Changed(flag) {
		s, _ := cmd.Flags().GetString(flag)
		return s, true, nil
	}
	return "", false, nil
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

func parseID(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimPrefix(s, "#"))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid ID %q", s)
	}
	return n, nil
}

// match resolves a user-supplied ID or name. An exact name wins over a
// substring, and an ambiguous substring is an error.
func match[T any](kind, query string, items []T, key func(T) (int, string)) (T, error) {
	var zero T
	var partial []T
	var names, hits []string
	for _, it := range items {
		id, name := key(it)
		names = append(names, name)
		if strconv.Itoa(id) == query || strings.EqualFold(name, query) {
			return it, nil
		}
		if query != "" && strings.Contains(strings.ToLower(name), strings.ToLower(query)) {
			partial = append(partial, it)
			hits = append(hits, name)
		}
	}
	switch len(partial) {
	case 1:
		return partial[0], nil
	case 0:
		return zero, fmt.Errorf("unknown %s %q, available: %s", kind, query, strings.Join(names, ", "))
	default:
		return zero, fmt.Errorf("ambiguous %s %q: %s", kind, query, strings.Join(hits, ", "))
	}
}

func invalid(msgs []string) error {
	if len(msgs) == 0 {
		return nil
	}
	return fmt.Errorf("rejected by OpenProject, nothing was changed: %s", strings.Join(msgs, "; "))
}
