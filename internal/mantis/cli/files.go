package cli

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nekogravitycat/tracker-cli/internal/kit"
	mantis "github.com/nekogravitycat/tracker-cli/internal/mantis/api"
)

// readUploads loads files and returns a listing for the confirmation preview.
func readUploads(paths []string) ([]mantis.Upload, string, error) {
	var uploads []mantis.Upload
	var listing strings.Builder
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", err
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, "", err
		}
		uploads = append(uploads, mantis.Upload{Name: filepath.Base(path), Content: base64.StdEncoding.EncodeToString(data)})
		fmt.Fprintf(&listing, "\n  attach: %s (%d bytes)", abs, len(data))
	}
	return uploads, listing.String(), nil
}

type saved struct {
	ID          int    `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type,omitempty"`
	Path        string `json:"path"`
}

func saveFile(dir string, f mantis.Attachment, overwrite bool) (saved, error) {
	data, err := base64.StdEncoding.DecodeString(f.Content)
	if err != nil {
		return saved{}, fmt.Errorf("file %d: %w", f.ID, err)
	}
	path, err := kit.SaveFile(dir, f.ID, f.Filename, overwrite, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
	return saved{ID: f.ID, Filename: f.Filename, ContentType: f.ContentType, Path: path}, err
}

func (a *app) attachCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "attach", Short: "Attachments (listed by 'mantis issue show')"}
	cmd.AddCommand(a.attachAddCommand(), a.attachGetCommand())
	return cmd
}

func (a *app) attachGetCommand() *cobra.Command {
	var dir string
	var ids []int
	var overwrite bool
	cmd := &cobra.Command{
		Use:   "get <issue-id>",
		Short: "Download an issue's attachments, including those on notes",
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
			files, err := client.Files(cmd.Context(), id)
			if err != nil {
				return err
			}
			if len(ids) > 0 {
				for _, want := range ids {
					if !slices.ContainsFunc(files, func(f mantis.Attachment) bool { return f.ID == want }) {
						return fmt.Errorf("issue %d has no attachment %d", id, want)
					}
				}
				files = slices.DeleteFunc(files, func(f mantis.Attachment) bool { return !slices.Contains(ids, f.ID) })
			}
			if dir == "" {
				dir = kit.DownloadDir("mantis-cli", id)
				overwrite = true
			}
			result := []saved{}
			for _, f := range files {
				if f.Content == "" {
					fmt.Fprintf(cmd.ErrOrStderr(), "skipped attachment %d (%s): the server has no content for it\n", f.ID, kit.Clean(f.Filename))
					continue
				}
				s, err := saveFile(dir, f, overwrite)
				if err != nil {
					return err
				}
				result = append(result, s)
			}
			if a.JSON {
				return kit.PrintJSON(cmd.OutOrStdout(), result)
			}
			for _, s := range result {
				fmt.Fprintln(human(cmd), s.Path)
			}
			if len(files) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "no attachments")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "target directory (default: a per-issue folder in the temp directory)")
	cmd.Flags().IntSliceVar(&ids, "id", nil, "download only these attachment IDs")
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "replace existing files in --dir")
	return cmd
}

func (a *app) attachAddCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "add <issue-id> <file>...",
		Short: "Upload files to an issue",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := kit.ParseID(args[0])
			if err != nil {
				return err
			}
			files, listing, err := readUploads(args[1:])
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
			if err := a.confirm(cmd, fmt.Sprintf("Upload to #%d %s%s", id, issue.Summary, listing)); err != nil {
				return err
			}
			if err := client.AddFiles(cmd.Context(), id, files); err != nil {
				return err
			}
			if a.JSON {
				return kit.PrintJSON(cmd.OutOrStdout(), map[string]int{"issue_id": id, "uploaded": len(files)})
			}
			fmt.Fprintf(human(cmd), "Uploaded %d file(s) to #%d\n", len(files), id)
			return nil
		},
	}
}
