package cli

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/nekogravitycat/tracker-cli/internal/openproject/api"
)

func (a *app) attachCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "attach", Short: "Attachments (listed by `opj wp show`)"}
	cmd.AddCommand(a.attachAddCmd(), a.attachGetCmd(), a.attachRmCmd())
	return cmd
}

func (a *app) attachAddCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "add <work-package-id> <file>...",
		Short: "Upload files to a work package",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			var changes []change
			for _, p := range args[1:] {
				st, err := os.Stat(p)
				if err != nil {
					return err
				}
				if !st.Mode().IsRegular() {
					return fmt.Errorf("%s is not a regular file", p)
				}
				changes = append(changes, change{"file", "", fmt.Sprintf("%s (%d bytes)", p, st.Size())})
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			w, err := getWP(ctx, c, id)
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Upload to #%d %s", id, w.Subject), changes); err != nil {
				return err
			}
			var done []api.Attachment
			for _, p := range args[1:] {
				f, err := os.Open(p)
				if err != nil {
					return err
				}
				at, err := c.Upload(ctx, id, filepath.Base(p), f)
				f.Close()
				if err != nil {
					return fmt.Errorf("upload %s (%d files already uploaded): %w", p, len(done), err)
				}
				done = append(done, at)
			}
			return a.print(done, func(out io.Writer) {
				for _, at := range done {
					fmt.Fprintf(out, "Uploaded attachment %d: %s\n", at.ID, at.FileName)
				}
			})
		},
	}
}

func (a *app) attachGetCmd() *cobra.Command {
	var out string
	cmd := &cobra.Command{
		Use:   "get <attachment-id>",
		Short: "Download an attachment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var at api.Attachment
			if err := c.Get(ctx, fmt.Sprintf("/attachments/%d", id), &at); err != nil {
				return err
			}
			dest := out
			if dest == "" {
				// The name comes from the server, so keep only its last element.
				dest = filepath.Base(at.FileName)
				if !filepath.IsLocal(dest) || dest == "." {
					return fmt.Errorf("unsafe file name %q, use --output", at.FileName)
				}
			}
			f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err != nil {
				return fmt.Errorf("create file: %w", err)
			}
			err = c.Download(ctx, id, f)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				os.Remove(dest)
				return err
			}
			return a.print(map[string]any{"saved": dest}, func(w io.Writer) { fmt.Fprintln(w, "Saved", dest) })
		},
	}
	cmd.Flags().StringVarP(&out, "output", "o", "", "destination file, must not exist (default: the attachment's name)")
	return cmd
}

func (a *app) attachRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <attachment-id>",
		Short: "Delete an attachment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			path := fmt.Sprintf("/attachments/%d", id)
			var at api.Attachment
			if err := c.Get(ctx, path, &at); err != nil {
				return err
			}
			if err := a.confirm("Permanently delete attachment", []change{{"file", "", fmt.Sprintf("%s (%d bytes)", at.FileName, at.FileSize)}}); err != nil {
				return err
			}
			if err := c.Do(ctx, http.MethodDelete, path, nil, nil); err != nil {
				return err
			}
			return a.print(map[string]any{"deleted": id}, func(w io.Writer) { fmt.Fprintf(w, "Deleted attachment %d\n", id) })
		},
	}
}
