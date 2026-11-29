package rollingdeadline

import (
	"net"
	"strings"
	"testing"
)

// notTCP is a listener whose connections are not TCP sockets (a Unix socket,
// a TLS or test wrapper): there is no send buffer to bound through it.
type notTCP struct{ net.Listener }

// A listener that cannot be paced is refused at start, never served unpaced.
func TestAListenerThatIsNotTCPIsRefused(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if _, err := Paced(notTCP{listener}); err == nil || !strings.Contains(err.Error(), "only a TCP listener") {
		t.Fatalf("got %v, want a refusal", err)
	}
}
