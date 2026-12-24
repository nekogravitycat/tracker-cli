package kit

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// SafeName turns an attachment name chosen by another user into a file name
// that is safe on every platform and cannot leave the target directory. The
// ID prefix keeps equal names apart, and keeps an upload from taking the name
// of a file that tools treat specially.
func SafeName(id int, filename string) string {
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

// DownloadDir is where attachments of one ticket go unless a directory is given.
// It is a cache, so files in it may be overwritten.
func DownloadDir(app string, ticket int) string {
	return filepath.Join(os.TempDir(), app, strconv.Itoa(ticket))
}

// SaveFile writes an attachment into dir under its safe name and returns the
// absolute path. A partly written file is removed.
func SaveFile(dir string, id int, filename string, overwrite bool, write func(io.Writer) error) (string, error) {
	path, err := filepath.Abs(filepath.Join(dir, SafeName(id, filename)))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if overwrite {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	out, err := os.OpenFile(path, flags, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("%s already exists: use --overwrite", path)
	}
	if err != nil {
		return "", err
	}
	err = write(out)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}
