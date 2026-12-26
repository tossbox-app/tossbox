package localsend

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SafeRelPath turns a received fileName (which may contain folders, as
// LocalSend sends directories as "folder/sub/file") into a clean relative
// path. It never escapes the destination: "..", absolute paths, drive
// letters and control characters are removed.
func SafeRelPath(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	var parts []string
	for _, p := range strings.Split(name, "/") {
		p = cleanComponent(p)
		if p == "" || p == "." || p == ".." {
			continue
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return "", errors.New("nome de arquivo inválido")
	}
	if len(parts) > 32 {
		return "", errors.New("pastas demais no nome do arquivo")
	}
	return filepath.Join(parts...), nil
}

func cleanComponent(p string) string {
	var b strings.Builder
	for _, r := range p {
		if r == utf8.RuneError || unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	s := strings.TrimSpace(b.String())
	if strings.Trim(s, ".") == "" {
		return "" // ".", ".." and "..." are never names we create
	}
	// Linux allows 255 bytes per name; cut at a rune boundary.
	for len(s) > 255 {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

// UniquePath returns dir/rel, or "name (1).ext", "name (2).ext"... when
// that file already exists. Folders in rel are kept (they merge).
func UniquePath(dir, rel string) string {
	p := filepath.Join(dir, rel)
	if _, err := os.Lstat(p); os.IsNotExist(err) {
		return p
	}
	base := filepath.Base(p)
	ext := filepath.Ext(base)
	if ext == base { // ".bashrc"
		ext = ""
	}
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i < 10000; i++ {
		c := filepath.Join(filepath.Dir(p), fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Lstat(c); os.IsNotExist(err) {
			return c
		}
	}
	return filepath.Join(filepath.Dir(p), fmt.Sprintf("%s (%d)%s", stem, os.Getpid(), ext))
}

// within reports whether path is inside dir.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
