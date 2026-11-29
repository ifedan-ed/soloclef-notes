package rollingdeadline

import (
	"fmt"
	"net"
	"syscall"
)

// # Progress is measured at the client, not at the kernel
//
// A rolling deadline asks "did the client accept this piece within the stall
// timeout?". On its own, a write does not answer that: it returns as soon as
// the piece is in this side's socket send buffer, and Linux grows that buffer
// by itself up to net.ipv4.tcp_wmem's maximum -- 4 MB by default, 32 MB on
// hosts tuned for throughput. A stream therefore starts by pouring megabytes
// into the kernel in an instant, and once the buffer is full the next write
// waits until the kernel wakes writers again, which it does only after a
// large share of the buffer (about a third) has drained. With a 32 MB buffer
// that is ~8 MB the client must read before one 256 KB piece is "accepted":
// a client reading steadily at 16 MB/s is seen to make no progress for half
// a second, and one at the documented floor of a piece per stall timeout is
// dropped while it is still reading. What was timed was the buffer, not the
// client.
//
// TCP_NOTSENT_LOWAT bounds the bytes that sit in the buffer *unsent*: the
// socket is writable only while fewer than notSentLimit bytes are waiting
// for the network. Bytes in flight are still bounded by the client's
// receive window, as always; what goes is the pile behind them. A write then
// completes when the client's reading has made room for it, so a piece's
// deadline measures the client's progress and nothing else, whatever the
// host's buffer settings are. It also keeps a slow viewer from parking
// megabytes of kernel memory on the server.
//
// It is set on each connection as it is accepted. Setting it once on the
// listening socket is not enough: Linux copies it to accepted sockets only
// for a plain TCP listener, and Go (1.24 on) listens with Multipath TCP
// where the kernel has it, whose accepted sockets start without it. JSON
// answers are a few kilobytes and never meet the limit.

// notSentLimit is the unsent bytes a connection may hold before a write
// waits: an eighth of a sendfile piece, so a piece completes once the client
// has made room for nearly all of it. Lower costs more wake-ups per stream;
// higher lets the buffer, not the client, decide when a piece is accepted.
// See BenchmarkStreamingAFile in internal/artifacts for what it costs.
const notSentLimit = sendfileChunk / 8

// Paced is the listener whose every connection measures a rolling deadline
// by what its client has taken (see above). The server must serve on it:
// on a connection it did not accept, the stall timeout of every streamed
// route measures the host's socket buffer instead.
//
// It fails, rather than handing back the listener as it was, for a listener
// that is not TCP or a system without the option: a server that cannot pace
// its streams truthfully should say so at start. The option is tried on the
// listening socket for that, so the answer comes before the first client.
func Paced(listener net.Listener) (net.Listener, error) {
	tcp, isTCP := listener.(*net.TCPListener)
	if !isTCP {
		return nil, fmt.Errorf("rollingdeadline: cannot pace a %T: only a TCP listener's connections have a send buffer to bound", listener)
	}
	if err := limitUnsentOn(tcp); err != nil {
		return nil, err
	}
	return pacedListener{tcp}, nil
}

// pacedListener sets the limit on each connection it accepts.
type pacedListener struct{ *net.TCPListener }

// Accept hands over the next connection with its unsent bytes bounded.
//
// A connection the option cannot be set on is closed and the next one
// taken. Returning the error instead would stop the server (net/http's
// Serve ends on an Accept error it does not know to be temporary), and
// serving it unbounded is the defect this file exists to remove. Once the
// option was set on the listener in Paced, the only socket that refuses it
// is one already reset by its peer, which loses nothing by being closed.
func (l pacedListener) Accept() (net.Conn, error) {
	for {
		connection, err := l.AcceptTCP()
		if err != nil {
			return nil, err
		}
		if limitUnsentOn(connection) == nil {
			return connection, nil
		}
		connection.Close()
	}
}

// limitUnsentOn sets the limit on a TCP socket, listening or connected.
func limitUnsentOn(socket interface {
	SyscallConn() (syscall.RawConn, error)
}) error {
	raw, err := socket.SyscallConn()
	if err != nil {
		return fmt.Errorf("rollingdeadline: %w", err)
	}
	var setErr error
	if err := raw.Control(func(fd uintptr) { setErr = limitUnsent(fd, notSentLimit) }); err != nil {
		return fmt.Errorf("rollingdeadline: %w", err)
	}
	if setErr != nil {
		return fmt.Errorf("rollingdeadline: bounding unsent bytes (TCP_NOTSENT_LOWAT): %w", setErr)
	}
	return nil
}
