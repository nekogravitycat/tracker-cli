package kit

import (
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
