package process

import (
	"os"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_worker/internal/broker"
)

// WorkerName is how this worker names itself in its log lines and in the
// origin of what it publishes. Unset it is this container's host, which is unique per replica and
// needs no configuration.
func WorkerName(getenv func(string) string) string {
	if given := strings.TrimSpace(getenv(broker.EnvName)); given != "" {
		return given
	}
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown"
	}
	return "go-worker@" + host
}
