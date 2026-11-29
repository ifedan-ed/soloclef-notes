package rollingdeadline

import "golang.org/x/sys/unix"

// limitUnsent sets TCP_NOTSENT_LOWAT on a socket.
func limitUnsent(fd uintptr, bytes int) error {
	return unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_NOTSENT_LOWAT, bytes)
}
