package metrics

import "strings"

// EnvAddr is where the scrape is served. Unset it is DefaultAddr, because a
// worker nobody can see is a queue whose stalls go unnoticed; the one value
// that turns it off is spelled "off".
const EnvAddr = "SOLOCLEF_WORKER_METRICS_ADDR"

// DefaultAddr is the port Go services conventionally serve /metrics on.
const DefaultAddr = ":9464"

// Off is the one value that stops the server being started.
const Off = "off"

// LoadAddr reads the address to serve on, or "" for no server at all.
func LoadAddr(getenv func(string) string) string {
	switch addr := strings.TrimSpace(getenv(EnvAddr)); addr {
	case "":
		return DefaultAddr
	case Off:
		return ""
	default:
		return addr
	}
}
