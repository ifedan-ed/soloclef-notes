package errorreporting

import (
	"strings"
	"testing"
)

func TestStartRefusesAMissingSwitchAndTakesOff(t *testing.T) {
	if _, err := Start(func(string) string { return "" }, "SOLOCLEF_WORKER_", "worker"); err == nil ||
		!strings.Contains(err.Error(), "SOLOCLEF_WORKER_ERROR_REPORTS_ENABLED is required") {
		t.Fatalf("no switch: %v", err)
	}
	reporter, err := Start(func(name string) string {
		if name == "SOLOCLEF_WORKER_ERROR_REPORTS_ENABLED" {
			return "false"
		}
		return ""
	}, "SOLOCLEF_WORKER_", "worker")
	if err != nil || reporter != nil {
		t.Fatalf("off: %v %v", reporter, err)
	}
}
