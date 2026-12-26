package localsend

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// OpenFile and StatFile open and describe the files to send. A platform
// can replace them to serve paths that are not plain files: the Android app
// sends content:// URIs from descriptors the system hands it.
var (
	OpenFile = func(name string) (io.ReadSeekCloser, error) { return os.Open(name) }
	StatFile = os.Stat
)

// BuildFiles expands items into the files to offer. Folders are walked and
// sent as "folder/sub/file", as the official apps do.
func BuildFiles(items []SendItem) ([]outFile, error) {
	var out []outFile
	for _, it := range items {
		if it.Text != nil {
			out = append(out, textFile(*it.Text))
			continue
		}
		fi, err := StatFile(it.Path)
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

	// Another Tossbox can take the rest of a file that stopped halfway, so
	// it is worth retrying a few times with a pause; LocalSend gets one
	// immediate retry from the start, as before.
	resume := p.Info.HasFeature(FeatureResume)
	attempts := 2
	if resume {
		attempts = c.ResumeAttempts
		if attempts <= 0 {
			attempts = 6
		}
	}
	delay := c.RetryDelay
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}

	for _, id := range ids {
		f := byID[id]
		var err error
		wait := delay
		for attempt := 0; attempt < attempts; attempt++ {
			if attempt > 0 && resume {
				select {
				case <-ctx.Done():
				case <-time.After(wait):
				}
				if wait *= 2; wait > 4*time.Second {
					wait = 4 * time.Second
				}
			}
			if ctx.Err() != nil {
				err = ctx.Err()
				break
			}
			mu.Lock()
			base := sent
			mu.Unlock()
			var offset int64
			err = c.uploadOne(ctx, p, resp.SessionID, id, resp.Files[id], f, resume, func(off int64) {
				offset = off
				mu.Lock()
				sent += off
				report(f.dto.FileName, true)
				mu.Unlock()
			}, func(n int) {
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
			if ctx.Err() != nil {
				break
			}
			if errors.As(err, &se) {
				// A resumed upload the receiver could not match starts
				// over; any other refusal is final.
				if resume && offset > 0 && (se.Code == 416 || se.Code == 422) {
					continue
				}
				break
			}
		}
		if err != nil {
			cancelRemote()
			if ctx.Err() != nil {
				return ctx.Err()
			}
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

// uploadOne sends one file. With resume, it first asks the receiver how
// much it already has and, if those bytes match ours, sends only the rest
// (started is told the offset used).
func (c *Client) uploadOne(ctx context.Context, p Peer, session, id, token string, f outFile, resume bool, started func(int64), count func(int)) error {
	if f.path == "" {
		started(0)
		return c.Upload(ctx, p, session, id, token, &countingReader{r: strings.NewReader(string(f.data)), fn: count}, f.dto.Size)
	}
	fh, err := OpenFile(f.path)
	if err != nil {
		return err
	}
	defer fh.Close()
	if !resume {
		started(0)
		return c.Upload(ctx, p, session, id, token, &countingReader{r: fh, fn: count}, f.dto.Size)
	}
	h := sha256.New()
	var offset int64
	if ri, err := c.ResumeOffset(ctx, p, session, id, token); err == nil && ri.Offset > 0 && ri.Offset < f.dto.Size {
		if _, err := io.CopyN(h, fh, ri.Offset); err == nil && strings.EqualFold(hex.EncodeToString(h.Sum(nil)), ri.SHA256) {
			offset = ri.Offset
		} else {
			h.Reset()
			if _, err := fh.Seek(0, io.SeekStart); err != nil {
				return err
			}
		}
	}
	started(offset)
	body := io.TeeReader(&countingReader{r: io.LimitReader(fh, f.dto.Size-offset), fn: count}, h)
	return c.upload(ctx, p, session, id, token, body, f.dto.Size-offset, offset, func() string { return hex.EncodeToString(h.Sum(nil)) })
}

// OutFile is a file ready to offer, for other routes (the server route).
type OutFile struct {
	DTO  FileDTO
	Path string // empty for text
	Data []byte
}

// PrepareFiles expands items like Send does (folders walked, text as a
// message file).
func PrepareFiles(items []SendItem) ([]OutFile, error) {
	fs, err := BuildFiles(items)
	if err != nil {
		return nil, err
	}
	out := make([]OutFile, len(fs))
	for i, f := range fs {
		out[i] = OutFile{DTO: f.dto, Path: f.path, Data: f.data}
	}
	return out, nil
}
