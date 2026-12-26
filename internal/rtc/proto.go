package rtc

// The transfer protocol on the data channel, between a sender (S) and a
// receiver (R). Text messages are JSON objects with "t"; binary messages
// are file data for the file announced last.
//
//	S → R  offer   {session, alias, files: [FileDTO]}
//	R → S  accept  {files: [id...]}  |  decline {code}  |  delivered (message shown)
//	for each accepted file:
//	S → R  ask     {id}                 how much of it is already there?
//	R → S  have    {id, offset, sha256}
//	S → R  file    {id, offset}  + binary chunks of the rest
//	S → R  end     {id, sha256}         SHA-256 of the whole file
//	R → S  ok      {id}  |  fail {id, error, retry}
//	S → R  done
//	either cancel  {reason}

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/tossbox-app/tossbox/internal/localsend"
	"github.com/tossbox-app/tossbox/internal/transfer"
)

type ctl struct {
	T       string              `json:"t"`
	Session string              `json:"session,omitempty"`
	Alias   string              `json:"alias,omitempty"`
	Files   []localsend.FileDTO `json:"files,omitempty"`
	IDs     []string            `json:"ids,omitempty"`
	ID      string              `json:"id,omitempty"`
	Offset  int64               `json:"offset,omitempty"`
	SHA256  string              `json:"sha256,omitempty"`
	Code    int                 `json:"code,omitempty"`
	Error   string              `json:"error,omitempty"`
	Reason  string              `json:"reason,omitempty"`
}

// ErrCanceledByPeer: the other side cancelled.
var ErrCanceledByPeer = errors.New("cancelado pelo outro aparelho")

func recvCtl(ctx context.Context, c *Conn) (ctl, error) {
	for {
		m, err := c.Recv(ctx)
		if err != nil {
			return ctl{}, err
		}
		if !m.Text {
			continue // stray data after a cancel
		}
		var x ctl
		if err := json.Unmarshal(m.Data, &x); err != nil {
			return ctl{}, fmt.Errorf("mensagem inválida: %w", err)
		}
		if x.T == "cancel" {
			return x, ErrCanceledByPeer
		}
		return x, nil
	}
}

// Send runs a transfer as the sender. The receiver's decision maps to the
// localsend errors (ErrDeclined, ...), so the core treats both routes alike.
func Send(ctx context.Context, c *Conn, session, alias string, files []localsend.OutFile, progress func(localsend.SendProgress)) error {
	stop := context.AfterFunc(ctx, func() { _ = c.SendJSON(ctl{T: "cancel", Reason: "sender"}) })
	defer stop()
	offer := ctl{T: "offer", Session: session, Alias: alias}
	byID := map[string]localsend.OutFile{}
	for _, f := range files {
		offer.Files = append(offer.Files, f.DTO)
		byID[f.DTO.ID] = f
	}
	progress(localsend.SendProgress{State: "waiting", Files: len(files)})
	if err := c.SendJSON(offer); err != nil {
		return err
	}
	ans, err := recvCtl(ctx, c)
	if err != nil {
		return err
	}
	switch ans.T {
	case "delivered":
		progress(localsend.SendProgress{State: "done", Files: len(files), FilesDone: len(files), Delivered: true})
		return nil
	case "decline":
		switch ans.Code {
		case 409:
			return localsend.ErrBusy
		default:
			return localsend.ErrDeclined
		}
	case "accept":
	default:
		return fmt.Errorf("resposta inesperada: %s", ans.T)
	}
	var ids []string
	var total int64
	for _, id := range ans.IDs {
		if f, ok := byID[id]; ok {
			ids = append(ids, id)
			total += f.DTO.Size
		}
	}
	sort.Slice(ids, func(i, j int) bool { return byID[ids[i]].DTO.FileName < byID[ids[j]].DTO.FileName })
	var sent int64
	last := time.Time{}
	report := func(name string, done int, force bool) {
		if force || time.Since(last) > 150*time.Millisecond {
			last = time.Now()
			progress(localsend.SendProgress{State: "sending", SessionID: session, Bytes: sent, Total: total, FileName: name, FilesDone: done, Files: len(ids)})
		}
	}
	report("", 0, true)
	for i, id := range ids {
		f := byID[id]
		n, err := sendOne(ctx, c, f, func(k int64) { sent += k; report(f.DTO.FileName, i, false) })
		if err != nil {
			return err
		}
		_ = n
		report(f.DTO.FileName, i+1, true)
	}
	if err := c.SendJSON(ctl{T: "done"}); err != nil {
		return err
	}
	c.Drain(ctx)
	progress(localsend.SendProgress{State: "done", SessionID: session, Bytes: total, Total: total, FilesDone: len(ids), Files: len(ids)})
	return nil
}

func sendOne(ctx context.Context, c *Conn, f localsend.OutFile, count func(int64)) (int64, error) {
	var r io.Reader
	h := sha256.New()
	var offset int64
	if f.Path == "" {
		r = strings.NewReader(string(f.Data))
	} else {
		fh, err := localsend.OpenFile(f.Path)
		if err != nil {
			return 0, err
		}
		defer fh.Close()
		if err := c.SendJSON(ctl{T: "ask", ID: f.DTO.ID}); err != nil {
			return 0, err
		}
		have, err := recvCtl(ctx, c)
		if err != nil {
			return 0, err
		}
		if have.T == "have" && have.Offset > 0 && have.Offset < f.DTO.Size {
			if _, err := io.CopyN(h, fh, have.Offset); err == nil && strings.EqualFold(hex.EncodeToString(h.Sum(nil)), have.SHA256) {
				offset = have.Offset
			} else {
				h.Reset()
				if _, err := fh.Seek(0, io.SeekStart); err != nil {
					return 0, err
				}
			}
		}
		r = io.LimitReader(fh, f.DTO.Size-offset)
	}
	if err := c.SendJSON(ctl{T: "file", ID: f.DTO.ID, Offset: offset}); err != nil {
		return 0, err
	}
	count(offset)
	buf := make([]byte, ChunkSize)
	var n int64
	for {
		k, err := io.ReadFull(r, buf)
		if k > 0 {
			h.Write(buf[:k])
			if err := c.SendData(ctx, append([]byte(nil), buf[:k]...)); err != nil {
				return n, err
			}
			n += int64(k)
			count(int64(k))
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			return n, err
		}
	}
	if err := c.SendJSON(ctl{T: "end", ID: f.DTO.ID, SHA256: hex.EncodeToString(h.Sum(nil))}); err != nil {
		return n, err
	}
	res, err := recvCtl(ctx, c)
	if err != nil {
		return n, err
	}
	if res.T != "ok" {
		return n, fmt.Errorf("%s: %s", f.DTO.FileName, res.Error)
	}
	return n, nil
}

// Proposal is what a sender offers.
type Proposal struct {
	Session string
	Alias   string
	Files   []localsend.FileDTO
	Message *string
	Total   int64
}

// Decision answers an offer: Status 0 accepts Accept into Folder; 204
// means a message was shown; anything else declines.
type Decision struct {
	Status int
	Accept []string
	Folder string
}

// Receiver is implemented by the core.
type Receiver interface {
	Decide(ctx context.Context, o Proposal) Decision
	// Event reports progress like localsend.ReceiveEvent kinds.
	Event(kind, fileID, fileName, path string, bytes, total int64, err string)
}

// Receive runs a transfer as the receiver. sender identifies the sending
// device for partial files (resume across connections).
func Receive(ctx context.Context, c *Conn, sender string, h Receiver) error {
	first, err := recvCtl(ctx, c)
	if err != nil {
		return err
	}
	if first.T != "offer" || len(first.Files) == 0 {
		return errors.New("oferta inválida")
	}
	o := Proposal{Session: first.Session, Alias: first.Alias, Files: first.Files}
	files := map[string]localsend.FileDTO{}
	for _, f := range first.Files {
		if f.ID == "" || f.Size < 0 || f.FileName == "" {
			return errors.New("oferta inválida")
		}
		files[f.ID] = f
		o.Total += f.Size
	}
	if msg, ok := localsend.MessageOf(files); ok {
		o.Message = &msg
	}
	dctx, dcancel := context.WithCancel(ctx)
	go func() {
		select {
		case <-c.Done():
			dcancel()
		case <-dctx.Done():
		}
	}()
	dec := h.Decide(dctx, o)
	dcancel()
	switch {
	case dec.Status == 204 || (dec.Status == 0 && o.Message != nil):
		return c.finalWord(ctx, ctl{T: "delivered"})
	case dec.Status != 0:
		return c.finalWord(ctx, ctl{T: "decline", Code: dec.Status})
	}
	accepted := map[string]bool{}
	var total int64
	for _, id := range dec.Accept {
		if f, ok := files[id]; ok {
			accepted[id] = true
			total += f.Size
		}
	}
	if err := c.SendJSON(ctl{T: "accept", IDs: dec.Accept}); err != nil {
		return err
	}
	var received int64
	lastEmit := time.Time{}
	var w *transfer.Writer
	var cur localsend.FileDTO
	abort := func() {
		if w != nil {
			w.Abort(true)
			w = nil
		}
	}
	defer abort()
	for {
		m, err := c.Recv(ctx)
		if err != nil {
			if ctx.Err() != nil {
				if w != nil {
					w.Abort(false)
					w = nil
				}
				_ = c.SendJSON(ctl{T: "cancel", Reason: "receiver"})
				h.Event("canceled", "", "", "", received, total, "")
				return ctx.Err()
			}
			h.Event("canceled", "", "", "", received, total, "a ligação caiu")
			return err
		}
		if !m.Text {
			if w == nil {
				return errors.New("dados sem arquivo anunciado")
			}
			if _, err := w.Write(m.Data); err != nil {
				return err
			}
			received += int64(len(m.Data))
			if time.Since(lastEmit) > 150*time.Millisecond {
				lastEmit = time.Now()
				h.Event("progress", cur.ID, cur.FileName, "", received, total, "")
			}
			continue
		}
		var x ctl
		if err := json.Unmarshal(m.Data, &x); err != nil {
			return err
		}
		switch x.T {
		case "ask":
			f, ok := files[x.ID]
			if !ok || !accepted[x.ID] {
				return errors.New("arquivo não aceito")
			}
			have := transfer.Resume{}
			if rel, err := transfer.SafeRelPath(f.FileName); err == nil {
				have = transfer.Query(dec.Folder, rel, metaOf(sender, f))
			}
			if err := c.SendJSON(ctl{T: "have", ID: x.ID, Offset: have.Offset, SHA256: have.SHA256}); err != nil {
				return err
			}
		case "file":
			f, ok := files[x.ID]
			if !ok || !accepted[x.ID] {
				return errors.New("arquivo não aceito")
			}
			rel, err := transfer.SafeRelPath(f.FileName)
			if err != nil {
				return err
			}
			abort()
			w, err = transfer.Create(dec.Folder, rel, metaOf(sender, f), x.Offset, true)
			if err != nil {
				_ = c.SendJSON(ctl{T: "fail", ID: x.ID, Error: err.Error()})
				return err
			}
			cur = f
			received += x.Offset
		case "end":
			if w == nil || x.ID != cur.ID {
				return errors.New("fim sem arquivo")
			}
			want := cur.Checksum()
			if want == "" {
				want = x.SHA256
			}
			mt, _ := cur.ModifiedTime()
			path, err := w.Finish(want, mt)
			w = nil
			if err != nil {
				h.Event("file_failed", cur.ID, cur.FileName, "", received, total, err.Error())
				_ = c.SendJSON(ctl{T: "fail", ID: cur.ID, Error: err.Error()})
				return err
			}
			h.Event("file_done", cur.ID, cur.FileName, path, received, total, "")
			if err := c.SendJSON(ctl{T: "ok", ID: cur.ID}); err != nil {
				return err
			}
		case "done":
			h.Event("finished", "", "", "", received, total, "")
			return nil
		case "cancel":
			if w != nil {
				w.Abort(false)
				w = nil
			}
			h.Event("canceled", "", "", "", received, total, "cancelado por quem enviava")
			return ErrCanceledByPeer
		}
	}
}

// finalWord sends a last message and waits for the other side to read it
// and hang up (closing at once could lose it).
func (c *Conn) finalWord(ctx context.Context, m ctl) error {
	if err := c.SendJSON(m); err != nil {
		return err
	}
	c.Drain(ctx)
	select {
	case <-c.Done():
	case <-time.After(3 * time.Second):
	case <-ctx.Done():
	}
	return nil
}

func metaOf(sender string, f localsend.FileDTO) transfer.Meta {
	mod := ""
	if f.Metadata != nil {
		mod = f.Metadata.Modified
	}
	return transfer.NewMeta(sender, f.FileName, f.Size, f.Checksum(), mod)
}
