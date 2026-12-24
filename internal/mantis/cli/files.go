package cli

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	mantis "github.com/nekogravitycat/tracker-cli/internal/mantis/api"
)

// readText returns a text given inline or as a file, where "-" means stdin.
func readText(cmd *cobra.Command, what, inline, source string) (string, error) {
	if inline != "" && source != "" {
		return "", fmt.Errorf("give the %s either inline or as a file, not both", what)
	}
	if source == "" {
		return strings.TrimSpace(inline), nil
	}
	var data []byte
	var err error
	if source == "-" {
		data, err = io.ReadAll(cmd.InOrStdin())
	} else {
		data, err = os.ReadFile(source)
	}
	if err != nil {
		return "", err
	}
	// Windows tools often write a byte order mark.
	return strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff")), nil
}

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

// localName turns an attachment name chosen by another user into a file name
// that is safe on every platform and cannot leave the target directory. The
// file ID prefix keeps equal names apart.
func localName(id int, filename string) string {
	safe := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, filename)
	safe = strings.TrimRight(safe, ". ")
	// Keep the name within common file system limits, preserving the extension.
	if len(safe) > 150 {
		ext := filepath.Ext(safe)
		if len(ext) > 20 {
			ext = ""
		}
		safe = strings.ToValidUTF8(safe[:150-len(ext)], "") + ext
	}
	return strconv.Itoa(id) + "-" + safe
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
	path, err := filepath.Abs(filepath.Join(dir, localName(f.ID, f.Filename)))
	if err != nil {
		return saved{}, err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if overwrite {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	out, err := os.OpenFile(path, flags, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return saved{}, fmt.Errorf("%s already exists: use --overwrite", path)
	}
	if err != nil {
		return saved{}, err
	}
	_, err = out.Write(data)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return saved{ID: f.ID, Filename: f.Filename, ContentType: f.ContentType, Path: path}, err
}

func (a *app) issueDownloadCommand() *cobra.Command {
	var dir string
	var ids []int
	var overwrite bool
	cmd := &cobra.Command{
		Use:   "download <id>",
		Short: "Download an issue's attachments, including those on notes",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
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
						return fmt.Errorf("issue %d has no file %d", id, want)
					}
				}
				files = slices.DeleteFunc(files, func(f mantis.Attachment) bool { return !slices.Contains(ids, f.ID) })
			}
			if dir == "" {
				dir = filepath.Join(os.TempDir(), "mantis-cli", strconv.Itoa(id))
				// The default directory is a cache, so a second download of the
				// same issue simply refreshes it.
				overwrite = true
			}
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return err
			}
			result := []saved{}
			for _, f := range files {
				if f.Content == "" {
					fmt.Fprintf(cmd.ErrOrStderr(), "skipped file %d (%s): the server has no content for it\n", f.ID, clean(f.Filename))
					continue
				}
				s, err := saveFile(dir, f, overwrite)
				if err != nil {
					return err
				}
				result = append(result, s)
			}
			if a.asJSON {
				return printJSON(cmd.OutOrStdout(), result)
			}
			for _, s := range result {
				fmt.Fprintln(cmd.OutOrStdout(), clean(s.Path))
			}
			if len(files) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "no attachments")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "target directory (default: a per-issue folder in the temp directory)")
	cmd.Flags().IntSliceVar(&ids, "file", nil, "download only these file IDs")
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "replace existing files in --dir")
	return cmd
}

func (a *app) issueNoteCommand() *cobra.Command {
	var text, source string
	var private bool
	var attach []string
	add := &cobra.Command{
		Use:     "add <id>",
		Short:   "Add a note to an issue",
		Example: "  mantis issue note add 123 --text \"Fixed in build 42\"",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			body, err := readText(cmd, "note", text, source)
			if err != nil {
				return err
			}
			if body == "" {
				return errors.New("the note is empty: use --text or --file")
			}
			files, listing, err := readUploads(attach)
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
			visibility := "public"
			if private {
				visibility = "private"
			}
			preview := fmt.Sprintf("Add a %s note to #%d %s\n---\n%s\n---%s", visibility, id, issue.Summary, body, listing)
			if err := a.confirm(cmd, preview); err != nil {
				return err
			}
			noteID, err := client.AddNote(cmd.Context(), id, mantis.NewNote{Text: body, Private: private, Files: files})
			if err != nil {
				return err
			}
			if a.asJSON {
				return printJSON(cmd.OutOrStdout(), map[string]int{"issue_id": id, "note_id": noteID})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Added note %d to #%d\n", noteID, id)
			return nil
		},
	}
	add.Flags().StringVar(&text, "text", "", "note text")
	add.Flags().StringVar(&source, "file", "", "read the note from a file, or - for stdin")
	add.Flags().BoolVar(&private, "private", false, "make the note private")
	add.Flags().StringArrayVar(&attach, "attach", nil, "file to attach to the note (repeatable)")
	a.addYes(add)

	cmd := &cobra.Command{Use: "note", Short: "Work with notes"}
	cmd.AddCommand(add)
	return cmd
}

func (a *app) issueAttachCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "attach <id> <file>...",
		Short: "Upload files to an issue",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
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
			if a.asJSON {
				return printJSON(cmd.OutOrStdout(), map[string]int{"issue_id": id, "uploaded": len(files)})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Uploaded %d file(s) to #%d\n", len(files), id)
			return nil
		},
	}
	a.addYes(cmd)
	return cmd
}
