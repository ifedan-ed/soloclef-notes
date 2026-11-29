package rollingdeadline

import (
	"net"
	"testing"

	"golang.org/x/sys/unix"
)

// The limit has to be on the connections the server writes to, not only on
// the listener: Go listens with Multipath TCP where the kernel has it, and
// then an option set on the listener is not copied to what it accepts.
func TestEveryAcceptedConnectionHasItsUnsentBytesBounded(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	listener, err = Paced(listener)
	if err != nil {
		t.Fatal(err)
	}
	client, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	accepted, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer accepted.Close()

	raw, err := accepted.(*net.TCPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var limit int
	var readErr error
	if err := raw.Control(func(fd uintptr) {
		limit, readErr = unix.GetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_NOTSENT_LOWAT)
	}); err != nil || readErr != nil {
		t.Fatal(err, readErr)
	}
	if limit != notSentLimit {
		t.Errorf("an accepted connection may hold %d unsent bytes, want %d", limit, notSentLimit)
	}
}
