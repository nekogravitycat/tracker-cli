package kit

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// Exit codes are part of the interface that scripts and agents rely on.
const (
	// ExitError covers usage errors and failed requests.
	ExitError = 1
	// ExitNotConfirmed means a write was previewed but not sent.
	ExitNotConfirmed = 3
)

// ErrNotConfirmed is returned when a write was not approved.
var ErrNotConfirmed = errors.New("not confirmed, nothing was changed")

// Report prints the error of a failed command and returns its exit code.
func Report(w io.Writer, err error) int {
	if errors.Is(err, ErrNotConfirmed) {
		fmt.Fprintln(w, err)
		return ExitNotConfirmed
	}
	fmt.Fprintln(w, "Error:", Clean(err.Error()))
	return ExitError
}

// Options are the flags every command accepts.
type Options struct {
	URL  string
	JSON bool
	Yes  bool
}

// Register adds the flags to the root command.
func (o *Options) Register(root *cobra.Command, urlUsage string) {
	f := root.PersistentFlags()
	f.StringVar(&o.URL, "url", "", urlUsage)
	f.BoolVar(&o.JSON, "json", false, "print JSON")
	f.BoolVarP(&o.Yes, "yes", "y", false, "write without asking for confirmation")
}

// Confirm shows what is about to be written and asks for approval. Without a
// terminal it refuses unless yes is set, so a script or agent cannot write by
// accident.
func Confirm(in io.Reader, w io.Writer, preview string, yes, interactive bool) error {
	w = CleanWriter(w)
	fmt.Fprintln(w, preview)
	switch {
	case yes:
		return nil
	case !interactive:
		fmt.Fprintln(w, "Re-run with --yes to apply.")
	case Ask(in, w, "Apply?"):
		return nil
	}
	return ErrNotConfirmed
}

// Text returns the value of a text flag, or the content of the file named by
// its file flag, without trailing line breaks. ok is false when neither was
// given. The two flags should be marked mutually exclusive.
func Text(cmd *cobra.Command, in io.Reader, flag, fileFlag string) (text string, ok bool, err error) {
	switch {
	case cmd.Flags().Changed(fileFlag):
		path, _ := cmd.Flags().GetString(fileFlag)
		text, err = ReadSource(in, path)
	case cmd.Flags().Changed(flag):
		text, _ = cmd.Flags().GetString(flag)
	default:
		return "", false, nil
	}
	return strings.TrimRight(text, "\r\n"), true, err
}

// Match resolves a user-supplied ID or name. An exact name wins over a
// substring, and an ambiguous substring is an error.
func Match[T any](kind, query string, items []T, key func(T) (int, string)) (T, error) {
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
