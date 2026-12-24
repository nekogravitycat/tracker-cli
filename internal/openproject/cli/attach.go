package cli

import (
	"fmt"
	"github.com/nekogravitycat/tracker-cli/internal/kit"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"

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
			id, err := kit.ParseID(args[0])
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

type savedFile struct {
	ID       int    `json:"id"`
	Filename string `json:"filename"`
	Path     string `json:"path"`
}

func (a *app) attachGetCmd() *cobra.Command {
	var dir string
	var ids []int
	var overwrite bool
	cmd := &cobra.Command{
		Use:   "get <work-package-id>",
		Short: "Download a work package's attachments",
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
			files, err := api.List[api.Attachment](ctx, c, fmt.Sprintf("/work_packages/%d/attachments", id), nil)
			if err != nil {
				return err
			}
			if len(ids) > 0 {
				for _, want := range ids {
					if !slices.ContainsFunc(files, func(f api.Attachment) bool { return f.ID == want }) {
						return fmt.Errorf("work package %d has no attachment %d", id, want)
					}
				}
				files = slices.DeleteFunc(files, func(f api.Attachment) bool { return !slices.Contains(ids, f.ID) })
			}
			if dir == "" {
				dir = kit.DownloadDir("opj", id)
				overwrite = true
			}
			result := []savedFile{}
			for _, f := range files {
				path, err := kit.SaveFile(dir, f.ID, f.FileName, overwrite, func(w io.Writer) error {
					return c.Download(ctx, f.ID, w)
				})
				if err != nil {
					return err
				}
				result = append(result, savedFile{ID: f.ID, Filename: f.FileName, Path: path})
			}
			if len(files) == 0 {
				fmt.Fprintln(a.err, "no attachments")
			}
			return a.print(result, func(w io.Writer) {
				for _, s := range result {
					fmt.Fprintln(w, s.Path)
				}
			})
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "target directory (default: a per-work-package folder in the temp directory)")
	cmd.Flags().IntSliceVar(&ids, "id", nil, "download only these attachment IDs")
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "replace existing files in --dir")
	return cmd
}

func (a *app) attachRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <attachment-id>",
		Short: "Delete an attachment",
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
