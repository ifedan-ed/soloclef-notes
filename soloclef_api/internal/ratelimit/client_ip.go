package ratelimit

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP is the client's address, in this order:
// CF-Connecting-IP, then X-Real-IP, then the first entry of X-Forwarded-For,
// then the socket peer.
//
// It can return the empty string: a header that is present but holds only
// whitespace is chosen and then stripped to nothing, and the limiter skips a
// request whose client it cannot name.
func ClientIP(request *http.Request) string {
	return clientFrom(request.Header.Get, request.RemoteAddr)
}

// clientFrom is ClientIP from a request's headers and socket peer, for a
// handler that is given those rather than the *http.Request (a Huma
// streaming handler: CountedClient).
func clientFrom(header func(string) string, remoteAddress string) string {
	if value := header("CF-Connecting-IP"); value != "" {
		return strings.TrimSpace(value)
	}
	if value := header("X-Real-IP"); value != "" {
		return strings.TrimSpace(value)
	}
	if value := header("X-Forwarded-For"); value != "" {
		first, _, _ := strings.Cut(value, ",")
		return strings.TrimSpace(first)
	}
	return peerAddress(remoteAddress)
}

// peerAddress is `request.client.host if request.client else "127.0.0.1"`.
func peerAddress(remoteAddress string) string {
	if remoteAddress == "" {
		return "127.0.0.1"
	}
	host, _, err := net.SplitHostPort(remoteAddress)
	if err != nil {
		return remoteAddress
	}
	return host
}
