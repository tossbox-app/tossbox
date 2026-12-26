package tbcore

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/tossbox-app/tossbox/internal/localsend"
)

// Files picked on Android come as content:// URIs: the app opens each one
// and hands the descriptor here, under a made-up path whose last part is the
// file name. The core then sends it like any other file, without a copy.
// Reads use pread (ReadAt), so retries and resume can reopen it freely.

type fdFile struct {
	f    *os.File
	size int64
}

var (
	fdMu    sync.Mutex
	fdFiles = map[string]fdFile{}
)

func init() {
	plainOpen, plainStat := localsend.OpenFile, localsend.StatFile
	localsend.OpenFile = func(name string) (io.ReadSeekCloser, error) {
		fdMu.Lock()
		e, ok := fdFiles[name]
		fdMu.Unlock()
		if !ok {
			return plainOpen(name)
		}
		return nopCloser{io.NewSectionReader(e.f, 0, e.size)}, nil
	}
	localsend.StatFile = func(name string) (fs.FileInfo, error) {
		fdMu.Lock()
		e, ok := fdFiles[name]
		fdMu.Unlock()
		if !ok {
			return plainStat(name)
		}
		return fdInfo{name: filepath.Base(name), size: e.size}, nil
	}
}

type nopCloser struct{ *io.SectionReader }

func (nopCloser) Close() error { return nil }

type fdInfo struct {
	name string
	size int64
}

func (i fdInfo) Name() string       { return i.name }
func (i fdInfo) Size() int64        { return i.size }
func (i fdInfo) Mode() fs.FileMode  { return 0o400 }
func (i fdInfo) ModTime() time.Time { return time.Time{} }
func (i fdInfo) IsDir() bool        { return false }
func (i fdInfo) Sys() any           { return nil }

// RegisterFile makes path (any absolute path ending in the file name) read
// from descriptor fd, which must be a regular file of size bytes. The
// descriptor is duplicated: the caller may close its own right away.
func RegisterFile(path string, fd int, size int64) error {
	if !filepath.IsAbs(path) || size < 0 {
		return errors.New("arquivo inválido")
	}
	nfd, err := syscall.Dup(fd)
	if err != nil {
		return err
	}
	syscall.CloseOnExec(nfd)
	fdMu.Lock()
	defer fdMu.Unlock()
	if old, ok := fdFiles[path]; ok {
		old.f.Close()
	}
	fdFiles[path] = fdFile{f: os.NewFile(uintptr(nfd), path), size: size}
	return nil
}

// ReleaseFile forgets a registered path and closes its descriptor.
func ReleaseFile(path string) {
	fdMu.Lock()
	defer fdMu.Unlock()
	if e, ok := fdFiles[path]; ok {
		e.f.Close()
		delete(fdFiles, path)
	}
}
