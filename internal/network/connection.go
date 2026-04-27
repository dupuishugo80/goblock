package network

import (
	"bufio"
	"context"
	"crypto/cipher"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// ErrEncryptionAlreadyEnabled is returned by EnableEncryption when
// invoked a second time on the same connection.
var ErrEncryptionAlreadyEnabled = errors.New("network: encryption already enabled")

// ErrCompressionAlreadyEnabled is returned by EnableCompression when
// invoked a second time on the same connection.
var ErrCompressionAlreadyEnabled = errors.New("network: compression already enabled")

// ErrInvalidCompressionThreshold is returned when EnableCompression is
// called with a negative threshold (the wire format requires the
// threshold to fit in an unsigned VarInt context).
var ErrInvalidCompressionThreshold = errors.New("network: compression threshold must be non-negative")

// writeOp is the unit of work consumed by the write goroutine. The
// channel of writeOp serialises both outbound frames and connection
// transitions (e.g. enabling compression) so that callbacks run in
// FIFO order with the frames they follow.
type writeOp struct {
	frame        []byte
	onAfterWrite func()
}

// connStreams bundles the connection's current read and write
// destinations behind a single atomic pointer so that swapping them
// (e.g. when AES-CFB8 is turned on) is observed atomically by both the
// read and write goroutines.
type connStreams struct {
	reader io.Reader
	writer io.Writer
}

type connReadProxy struct{ conn *Connection }

func (proxy connReadProxy) Read(p []byte) (int, error) {
	return proxy.conn.streams.Load().reader.Read(p)
}

type connWriteProxy struct{ conn *Connection }

func (proxy connWriteProxy) Write(p []byte) (int, error) {
	return proxy.conn.streams.Load().writer.Write(p)
}

// State enumerates the connection's protocol state. Transitions are
// driven by handlers (handshake → status or login → configuration →
// play).
type State int32

const (
	StateHandshake State = iota
	StateStatus
	StateLogin
	StateConfiguration
	StatePlay
)

func (s State) String() string {
	switch s {
	case StateHandshake:
		return "handshake"
	case StateStatus:
		return "status"
	case StateLogin:
		return "login"
	case StateConfiguration:
		return "configuration"
	case StatePlay:
		return "play"
	}
	return "unknown"
}

// PacketDispatcher routes a decoded frame (packet ID + body) to the
// handler appropriate for the connection's current state. The
// dispatcher MUST NOT block — long-running work must be offloaded to
// its own context-controlled goroutine.
type PacketDispatcher interface {
	Dispatch(connection *Connection, packetID int32, body []byte) error
}

// Connection holds the per-client state. It owns its own context,
// derived from the listener's serverCtx, plus a write channel that
// serialises outbound frames.
type Connection struct {
	netConn              net.Conn
	streams              atomic.Pointer[connStreams]
	encryptionEnabled    atomic.Bool
	compressionEnabled   atomic.Bool
	compressionThreshold atomic.Int32
	connCtx              context.Context
	cancelConnCtx        context.CancelFunc
	state                atomic.Int32
	writeChannel         chan writeOp
	closed               atomic.Bool
	remoteAddr           string
	logger               *slog.Logger
	closeOnce            sync.Once
}

func newConnection(parentCtx context.Context, netConn net.Conn) *Connection {
	connCtx, cancelConnCtx := context.WithCancel(parentCtx)
	remoteAddr := netConn.RemoteAddr().String()
	connection := &Connection{
		netConn:       netConn,
		connCtx:       connCtx,
		cancelConnCtx: cancelConnCtx,
		writeChannel:  make(chan writeOp, 32),
		remoteAddr:    remoteAddr,
		logger:        slog.With("remote", remoteAddr),
	}
	connection.streams.Store(&connStreams{reader: netConn, writer: netConn})
	connection.compressionThreshold.Store(compressionDisabled)
	return connection
}

// EnableCompression switches the connection to the Notchian compressed
// frame format using the given threshold (payloads at or above this
// many bytes are zlib-compressed; smaller payloads ship raw with
// data_length = 0). The flip is queued through the write channel so
// any frames already enqueued by the caller (typically the SetCompression
// packet itself) ship in the previous format. May only be called once
// per connection.
func (c *Connection) EnableCompression(threshold int32) error {
	if threshold < 0 {
		return fmt.Errorf("%w: %d", ErrInvalidCompressionThreshold, threshold)
	}
	if !c.compressionEnabled.CompareAndSwap(false, true) {
		return ErrCompressionAlreadyEnabled
	}
	flip := writeOp{onAfterWrite: func() {
		c.compressionThreshold.Store(threshold)
	}}
	select {
	case c.writeChannel <- flip:
		return nil
	case <-c.connCtx.Done():
		c.compressionEnabled.Store(false)
		return c.connCtx.Err()
	}
}

// EnableEncryption swaps the connection's read and write paths so that
// every subsequent byte is AES-CFB8 (de)crypted with the supplied
// shared secret. The shared secret doubles as both AES key and IV per
// the Notchian protocol. May only be called once per connection.
func (c *Connection) EnableEncryption(sharedSecret []byte) error {
	if !c.encryptionEnabled.CompareAndSwap(false, true) {
		return ErrEncryptionAlreadyEnabled
	}
	encrypt, decrypt, err := NewCipherStreams(sharedSecret)
	if err != nil {
		c.encryptionEnabled.Store(false)
		return err
	}
	current := c.streams.Load()
	c.streams.Store(&connStreams{
		reader: cipher.StreamReader{S: decrypt, R: current.reader},
		writer: cipher.StreamWriter{S: encrypt, W: current.writer},
	})
	return nil
}

// State returns the current protocol state.
func (c *Connection) State() State { return State(c.state.Load()) }

// SetState atomically updates the protocol state.
func (c *Connection) SetState(state State) {
	previous := State(c.state.Swap(int32(state)))
	c.logger.Debug("state transition", "from", previous, "to", state)
}

// Logger returns the connection-scoped logger (already tagged with
// remote address).
func (c *Connection) Logger() *slog.Logger { return c.logger }

// RemoteAddr returns the textual remote address.
func (c *Connection) RemoteAddr() string { return c.remoteAddr }

// Context exposes the connection lifetime; cancelled when the
// connection closes for any reason.
func (c *Connection) Context() context.Context { return c.connCtx }

// SendPacket encodes a packet ID + body into a frame and queues it
// for write.
func (c *Connection) SendPacket(packetID int32, body []byte) {
	writer := codec.NewWriterSize(len(body) + 8)
	writer.VarInt(packetID)
	writer.AppendBytes(body)
	c.sendFrame(writer.Bytes())
}

// SendRawFrame queues a fully-formed frame body (without length
// prefix). Used by callers that already have packet ID + body packed.
func (c *Connection) SendRawFrame(frame []byte) { c.sendFrame(frame) }

func (c *Connection) sendFrame(frame []byte) {
	if c.closed.Load() {
		return
	}
	select {
	case c.writeChannel <- writeOp{frame: frame}:
	case <-c.connCtx.Done():
	}
}

// Close signals shutdown. Idempotent.
func (c *Connection) Close() {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		c.cancelConnCtx()
		_ = c.netConn.Close()
	})
}

// FlushAndClose closes the connection after every frame currently
// queued in the write channel has been written. Use this for graceful
// disconnects (e.g. login Disconnect) where the final packet must
// reach the wire before the underlying socket is torn down.
func (c *Connection) FlushAndClose() {
	if c.closed.Load() {
		return
	}
	select {
	case c.writeChannel <- writeOp{onAfterWrite: c.Close}:
	case <-c.connCtx.Done():
		c.Close()
	}
}

func (c *Connection) run(dispatcher PacketDispatcher, finished *sync.WaitGroup) {
	defer finished.Done()

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		c.writeLoop()
	}()

	c.readLoop(dispatcher)
	c.Close()
	<-writeDone
}

func (c *Connection) readLoop(dispatcher PacketDispatcher) {
	bufferedReader := bufio.NewReader(connReadProxy{conn: c})
	for {
		if c.connCtx.Err() != nil {
			return
		}
		frame, err := readFrame(bufferedReader, c.compressionThreshold.Load)
		if err != nil {
			if errors.Is(err, io.EOF) {
				c.logger.Info("client disconnected", "state", c.State())
			} else if c.connCtx.Err() == nil {
				c.logger.Warn("read frame failed", "state", c.State(), "err", err)
			}
			return
		}
		reader := codec.NewReader(frame)
		packetID, err := reader.VarInt()
		if err != nil {
			c.logger.Warn("frame missing packet id", "err", err)
			return
		}
		if err := dispatcher.Dispatch(c, packetID, reader.Bytes()); err != nil {
			c.logger.Warn("dispatch error", "state", c.State(), "packet_id", packetID, "err", err)
			return
		}
	}
}

func (c *Connection) writeLoop() {
	for {
		select {
		case <-c.connCtx.Done():
			return
		case op := <-c.writeChannel:
			if op.frame != nil {
				if err := writeFrame(connWriteProxy{conn: c}, op.frame, c.compressionThreshold.Load()); err != nil {
					if c.connCtx.Err() == nil {
						c.logger.Warn("write frame failed", "err", err)
					}
					return
				}
			}
			if op.onAfterWrite != nil {
				op.onAfterWrite()
			}
		}
	}
}
