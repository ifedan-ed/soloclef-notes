package routing

import "slices"

// IgnoresResult reports whether a task's outcome is never read, which is a
// property of the task rather than of the call that publishes it, so a
// producer sets the `ignore_result` header for it without any call site
// saying so.
//
// The worker writes no result rows, so the header is informational: it says
// in the message itself that nothing waits on the outcome. The naming task is
// listed because its outcome is the notebook's title, written by the task,
// not returned.
var ignoresResult = []string{
	"notebook_autoname",
}

// IgnoresResult is the question a producer asks before it writes the header.
func IgnoresResult(task string) bool {
	return slices.Contains(ignoresResult, task)
}
