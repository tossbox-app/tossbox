package localsend

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// SendItem is something to send: a file or folder path, or a text.
type SendItem struct {
	Path string
	Text *string
}

// SendProgress reports an outgoing transfer.
type SendProgress struct {
	State     string // "waiting" | "sending" | "done"
	SessionID string
	Bytes     int64
	Total     int64
	FileName  string
	FilesDone int
	Files     int
	Delivered bool // for "done": the receiver had nothing to download (message shown)
}

type outFile struct {
	dto  FileDTO
	path string // empty for text
	data []byte
}

// BuildFiles expands items into the files to offer. Folders are walked and
// sent as "folder/sub/file", as the official apps do.
func BuildFiles(items []SendItem) ([]outFile, error) {
	var out []outFile
	for _, it := range items {
		if it.Text != nil {
			out = append(out, textFile(*it.Text))
			continue
		}
		fi, err := os.Stat(it.Path)
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() {
			out = append(out, pathFile(it.Path, filepath.Base(it.Path), fi))
			continue
		}
		root := filepath.Dir(filepath.Clean(it.Path))
		err = filepath.WalkDir(it.Path, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			out = append(out, pathFile(p, filepath.ToSlash(rel), info))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, errors.New("nada para enviar")
	}
	return out, nil
}

func textFile(text string) outFile {
	id := newID()
	f := FileDTO{ID: id, FileName: id + ".txt", Size: int64(len(text)), FileType: "text/plain"}
	if len(text) <= MaxMessageBytes {
		t := text
		f.Preview = &t
	}
	return outFile{dto: f, data: []byte(text)}
}

func pathFile(path, name string, fi fs.FileInfo) outFile {
	mt := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	if i := strings.IndexByte(mt, ';'); i >= 0 {
		mt = mt[:i]
	}
	if mt == "" {
		mt = "application/octet-stream"
	}
	f := FileDTO{
		ID:       newID(),
		FileName: name,
		Size:     fi.Size(),
		FileType: mt,
		Metadata: &FileMetadata{Modified: fi.ModTime().UTC().Format(time.RFC3339)},
	}
	return outFile{dto: f, path: path}
}

type countingReader struct {
	r  io.Reader
	fn func(int)
}

func (c *countingReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	if n > 0 {
		c.fn(n)
	}
	return n, err
}

// Send runs a whole transfer: prepare-upload, then the uploads. On
// cancellation (ctx) it tells the receiver. sessionStarted receives the
// receiver's session id as soon as it is known.
func (c *Client) Send(ctx context.Context, p Peer, items []SendItem, pin string, progress func(SendProgress)) error {
	files, err := BuildFiles(items)
	if err != nil {
		return err
	}
	offer := map[string]FileDTO{}
	byID := map[string]outFile{}
	var total int64
	for _, f := range files {
		offer[f.dto.ID] = f.dto
		byID[f.dto.ID] = f
	}
	progress(SendProgress{State: "waiting", Files: len(files)})
	resp, err := c.PrepareUpload(ctx, p, offer, pin)
	if err != nil {
		return err
	}
	if resp == nil {
		progress(SendProgress{State: "done", Files: len(files), FilesDone: len(files), Delivered: true})
		return nil
	}
	ids := make([]string, 0, len(resp.Files))
	for id := range resp.Files {
		if _, ok := byID[id]; ok {
			ids = append(ids, id)
			total += byID[id].dto.Size
		}
	}
	sort.Slice(ids, func(i, j int) bool { return byID[ids[i]].dto.FileName < byID[ids[j]].dto.FileName })

	var mu sync.Mutex
	var sent int64
	var last time.Time
	done := 0
	report := func(name string, force bool) {
		if force || time.Since(last) > 150*time.Millisecond {
			last = time.Now()
			progress(SendProgress{State: "sending", SessionID: resp.SessionID, Bytes: sent, Total: total, FileName: name, FilesDone: done, Files: len(ids)})
		}
	}
	report("", true)

	cancelRemote := func() {
		cctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = c.Cancel(cctx, p, resp.SessionID)
	}

	for _, id := range ids {
		f := byID[id]
		var err error
		for attempt := 0; attempt < 2; attempt++ {
			var base int64
			mu.Lock()
			base = sent
			mu.Unlock()
			err = c.uploadOne(ctx, p, resp.SessionID, id, resp.Files[id], f, func(n int) {
				mu.Lock()
				sent += int64(n)
				report(f.dto.FileName, false)
				mu.Unlock()
			})
			if err == nil {
				break
			}
			mu.Lock()
			sent = base
			mu.Unlock()
			var se *StatusError
			if ctx.Err() != nil || errors.As(err, &se) {
				break // cancelled, or the receiver refused: retrying won't help
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				cancelRemote()
				return ctx.Err()
			}
			cancelRemote()
			return err
		}
		mu.Lock()
		done++
		report(f.dto.FileName, true)
		mu.Unlock()
	}
	progress(SendProgress{State: "done", SessionID: resp.SessionID, Bytes: total, Total: total, FilesDone: done, Files: len(ids)})
	return nil
}

func (c *Client) uploadOne(ctx context.Context, p Peer, session, id, token string, f outFile, count func(int)) error {
	var r io.Reader
	if f.path == "" {
		r = strings.NewReader(string(f.data))
	} else {
		fh, err := os.Open(f.path)
		if err != nil {
			return err
		}
		defer fh.Close()
		r = fh
	}
	return c.Upload(ctx, p, session, id, token, &countingReader{r: r, fn: count}, f.dto.Size)
}
