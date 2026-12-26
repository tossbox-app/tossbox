//go:build unix

package server

import (
	"os"
	"syscall"
)

// matchOwner gives paths the owner of ref, when running as root.
func matchOwner(ref string, paths ...string) {
	if os.Geteuid() != 0 {
		return
	}
	fi, err := os.Stat(ref)
	if err != nil {
		return
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return
	}
	for _, p := range paths {
		_ = os.Chown(p, int(st.Uid), int(st.Gid))
	}
}
