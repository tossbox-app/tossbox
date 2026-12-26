package localsend

import "github.com/tossbox-app/tossbox/internal/transfer"

// SafeRelPath: see transfer.SafeRelPath.
func SafeRelPath(name string) (string, error) { return transfer.SafeRelPath(name) }

// UniquePath: see transfer.UniquePath.
func UniquePath(dir, rel string) string { return transfer.UniquePath(dir, rel) }

func within(dir, path string) bool { return transfer.Within(dir, path) }
