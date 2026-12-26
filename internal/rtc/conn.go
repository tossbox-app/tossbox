// Package rtc wraps a WebRTC data channel (Pion) as a simple message pipe:
// text messages carry JSON control, binary messages carry file data, with
// back-pressure so a fast sender does not buffer the whole file in memory.
package rtc

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
)

// ChunkSize is the size of file data messages (all browsers accept it).
const ChunkSize = 64 << 10

const (
	highWater = 4 << 20 // stop writing above this much buffered
	lowWater  = 1 << 20 // resume below this
)

// ErrClosed is returned once the connection is gone.
var ErrClosed = errors.New("conexão encerrada")

// Options configure a connection.
type Options struct {
	ICE []webrtc.ICEServer
	// RelayOnly forces the TURN relay (tests, troubleshooting).
	RelayOnly bool
}

// Message is a received message.
type Message struct {
	Text bool
	Data []byte
}

// Conn is one peer connection with one data channel.
type Conn struct {
	pc *webrtc.PeerConnection

	mu     sync.Mutex
	dc     *webrtc.DataChannel
	open   chan struct{}
	closed chan struct{}
	low    chan struct{}
	once   sync.Once
	msgs   chan Message
	err    error
}

func newConn(o Options) (*Conn, error) {
	se := webrtc.SettingEngine{}
	se.SetICETimeouts(8*time.Second, 25*time.Second, 2*time.Second)
	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))
	cfg := webrtc.Configuration{ICEServers: o.ICE}
	if o.RelayOnly {
		cfg.ICETransportPolicy = webrtc.ICETransportPolicyRelay
	}
	pc, err := api.NewPeerConnection(cfg)
	if err != nil {
		return nil, err
	}
	c := &Conn{pc: pc, open: make(chan struct{}), closed: make(chan struct{}), low: make(chan struct{}, 1), msgs: make(chan Message, 256)}
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateFailed || s == webrtc.PeerConnectionStateClosed {
			c.shut(errors.New("ligação WebRTC caiu"))
		}
	})
	return c, nil
}

func (c *Conn) attach(dc *webrtc.DataChannel) {
	c.mu.Lock()
	c.dc = dc
	c.mu.Unlock()
	dc.SetBufferedAmountLowThreshold(lowWater)
	dc.OnBufferedAmountLow(func() {
		select {
		case c.low <- struct{}{}:
		default:
		}
	})
	dc.OnOpen(func() {
		select {
		case <-c.open:
		default:
			close(c.open)
		}
	})
	dc.OnClose(func() { c.shut(ErrClosed) })
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		select {
		case c.msgs <- Message{Text: m.IsString, Data: m.Data}:
		case <-c.closed:
		}
	})
}

func (c *Conn) shut(err error) {
	c.once.Do(func() {
		c.mu.Lock()
		c.err = err
		c.mu.Unlock()
		close(c.closed)
	})
}

func gather(ctx context.Context, pc *webrtc.PeerConnection) (string, error) {
	done := webrtc.GatheringCompletePromise(pc)
	select {
	case <-done:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return pc.LocalDescription().SDP, nil
}

// Offer starts a connection as the caller and returns the offer SDP (with
// all candidates).
func Offer(ctx context.Context, o Options) (*Conn, string, error) {
	c, err := newConn(o)
	if err != nil {
		return nil, "", err
	}
	dc, err := c.pc.CreateDataChannel("tossbox", nil)
	if err != nil {
		c.Close()
		return nil, "", err
	}
	c.attach(dc)
	offer, err := c.pc.CreateOffer(nil)
	if err == nil {
		err = c.pc.SetLocalDescription(offer)
	}
	if err != nil {
		c.Close()
		return nil, "", err
	}
	sdp, err := gather(ctx, c.pc)
	if err != nil {
		c.Close()
		return nil, "", err
	}
	return c, sdp, nil
}

// SetAnswer completes a connection started with Offer.
func (c *Conn) SetAnswer(sdp string) error {
	return c.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdp})
}

// Answer accepts an offer and returns the answer SDP.
func Answer(ctx context.Context, o Options, offer string) (*Conn, string, error) {
	c, err := newConn(o)
	if err != nil {
		return nil, "", err
	}
	c.pc.OnDataChannel(func(dc *webrtc.DataChannel) { c.attach(dc) })
	if err := c.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		c.Close()
		return nil, "", err
	}
	ans, err := c.pc.CreateAnswer(nil)
	if err == nil {
		err = c.pc.SetLocalDescription(ans)
	}
	if err != nil {
		c.Close()
		return nil, "", err
	}
	sdp, err := gather(ctx, c.pc)
	if err != nil {
		c.Close()
		return nil, "", err
	}
	return c, sdp, nil
}

// WaitOpen waits until the data channel can carry messages.
func (c *Conn) WaitOpen(ctx context.Context) error {
	select {
	case <-c.open:
		return nil
	case <-c.closed:
		return c.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Err is why the connection closed.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		return ErrClosed
	}
	return c.err
}

// Done is closed when the connection ends.
func (c *Conn) Done() <-chan struct{} { return c.closed }

// SendJSON sends a control message.
func (c *Conn) SendJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := c.waitRoom(context.Background()); err != nil {
		return err
	}
	return c.channel().SendText(string(b))
}

// SendData sends file data, waiting while too much is buffered.
func (c *Conn) SendData(ctx context.Context, b []byte) error {
	if err := c.waitRoom(ctx); err != nil {
		return err
	}
	return c.channel().Send(b)
}

func (c *Conn) channel() *webrtc.DataChannel {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dc
}

func (c *Conn) waitRoom(ctx context.Context) error {
	for {
		dc := c.channel()
		if dc == nil {
			return ErrClosed
		}
		select {
		case <-c.closed:
			return c.Err()
		default:
		}
		if dc.BufferedAmount() < highWater {
			return nil
		}
		select {
		case <-c.low:
		case <-time.After(200 * time.Millisecond):
		case <-c.closed:
			return c.Err()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Drain waits until everything sent has left the buffer (before closing).
func (c *Conn) Drain(ctx context.Context) {
	for {
		dc := c.channel()
		if dc == nil || dc.BufferedAmount() == 0 {
			return
		}
		select {
		case <-time.After(50 * time.Millisecond):
		case <-c.closed:
			return
		case <-ctx.Done():
			return
		}
	}
}

// Recv returns the next message.
func (c *Conn) Recv(ctx context.Context) (Message, error) {
	select {
	case m := <-c.msgs:
		return m, nil
	case <-c.closed:
		select {
		case m := <-c.msgs:
			return m, nil
		default:
		}
		return Message{}, c.Err()
	case <-ctx.Done():
		return Message{}, ctx.Err()
	}
}

// Path reports how the connection travels: "direct" or "relay".
func (c *Conn) Path() string {
	sctp := c.pc.SCTP()
	if sctp == nil || sctp.Transport() == nil || sctp.Transport().ICETransport() == nil {
		return ""
	}
	p, err := sctp.Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || p == nil {
		return ""
	}
	if p.Local.Typ == webrtc.ICECandidateTypeRelay || p.Remote.Typ == webrtc.ICECandidateTypeRelay {
		return "relay"
	}
	return "direct"
}

// Close ends the connection.
func (c *Conn) Close() error {
	c.shut(ErrClosed)
	return c.pc.Close()
}
