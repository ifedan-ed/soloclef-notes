package installedbuilds

import (
	"strings"
	"testing"
)

// The snapshots load, each typed from the openapi.json its build used, and
// each calls the routes every Go-era build calls at launch: a snapshot that
// lost those would pin nothing.
func TestTheSnapshotsAreTheInstalledBuilds(t *testing.T) {
	builds := mustLoad(t)
	for _, build := range builds {
		calls := map[string]bool{}
		for _, call := range build.Calls {
			calls[call.Operation()] = true
		}
		for _, launch := range []string{"GET /users/me", "POST /auth/jwt/refresh", "GET /api/v1/notifications/unread-counts-batch", "GET /api/v1/notebooks"} {
			if !calls[launch] {
				t.Errorf("%s: calls.json lacks %s", build.Label(), launch)
			}
		}
		if len(build.Calls) < 100 {
			t.Errorf("%s: only %d calls read from its source", build.Label(), len(build.Calls))
		}
	}
}

// installed is the snapshot of the one build held: iPhone 1.2.0 (App Store
// build 5). The tests below read a real snapshot rather than a made-up
// one, so they name it.
const installed = "ios-1.2.0-build5-fd7be7fc9"

// snapshot is one build's snapshot by its directory.
func snapshot(t *testing.T, dir string) Build {
	t.Helper()
	for _, build := range mustLoad(t) {
		if build.Dir == dir {
			return build
		}
	}
	t.Fatalf("no snapshot %s", dir)
	return Build{}
}

func call(t *testing.T, build Build, operation string) Call {
	t.Helper()
	for _, c := range build.Calls {
		if c.Operation() == operation {
			return c
		}
	}
	t.Fatalf("%s does not call %s", build.Label(), operation)
	return Call{}
}

// The installed bundle reads only the status count from the badge's batch
// (an announcements count went missing once and crashed an older bundle on
// 2026-11-13), read against the snapshot itself.
func TestTheUnreadCountsAreReadAsTheBuildReadsThem(t *testing.T) {
	build := snapshot(t, installed)
	batch := call(t, build, "GET /api/v1/notifications/unread-counts-batch")

	broken := build.CheckAnswer(batch, 200, []byte(`{"announcements":{"total_unread":0,"recent_unread":0}}`))
	if len(broken) != 1 || !strings.Contains(broken[0], "status") || !strings.Contains(broken[0], "missing") {
		t.Errorf("the answer without status: %q", broken)
	}
	if fine := build.CheckAnswer(batch, 200, []byte(`{"status":{"total_unread":4,"recent_unread":2}}`)); len(fine) != 0 {
		t.Errorf("the answer the server sends: %q", fine)
	}
	if !build.RequiresField(batch, "status") || !build.RequiresField(batch, "status.total_unread") || build.RequiresField(batch, "announcements") {
		t.Error("RequiresField does not read the snapshot's fields")
	}
}

// What else counts as breaking, and what does not.
func TestAnAnswerIsReadAsTheBuildReadsIt(t *testing.T) {
	build := snapshot(t, installed)
	notebooks := call(t, build, "GET /api/v1/notebooks")
	me := call(t, build, "GET /users/me")
	for _, c := range []struct {
		name string
		call Call
		body string
		says []string
	}{
		{"an extra field is ignored", me, `{"id":"u","email":"a@b.c","credit_micros_balance":0,"display_name":null,"something_new":1}`, nil},
		{"a wrong type", me, `{"id":7,"email":"a@b.c","credit_micros_balance":0}`, []string{"id: is integer 7, the build reads string"}},
		{"null where the build does not allow it", me, `{"id":"u","email":null,"credit_micros_balance":0}`, []string{"email: is null"}},
		{"not JSON", me, `<html>`, []string{"not JSON"}},
		{"a list's item", notebooks, `[{"id":"one"}]`, []string{"[0].id: is string"}},
	} {
		got := strings.Join(build.CheckAnswer(c.call, 200, []byte(c.body)), "\n")
		if len(c.says) == 0 && got != "" {
			t.Errorf("%s: %s", c.name, got)
		}
		for _, piece := range c.says {
			if !strings.Contains(got, piece) {
				t.Errorf("%s: %q does not say %q", c.name, got, piece)
			}
		}
	}
}

// The registry's needs are read from the snapshots: a query value is needed
// when the build sends it, a field when the build requires it.
func TestANeedIsReadFromWhatTheBuildSends(t *testing.T) {
	builds := mustLoad(t)
	for _, c := range []struct {
		need Need
		want bool
	}{
		{Need{Operation: "GET /api/v1/notifications", Query: [2]string{"category", "status"}}, true},
		{Need{Operation: "GET /api/v1/notifications", Query: [2]string{"category", "announcements"}}, false},
		{Need{Operation: "GET /api/v1/notifications/unread-counts-batch", Field: "status"}, true},
		{Need{Operation: "GET /api/v1/notifications/unread-counts-batch", Field: "announcements"}, false},
		{Need{Operation: "GET /api/v1/folders", Field: "created_by_id"}, true},
		{Need{Operation: "GET /api/v1/notebook-links"}, false},
		{Need{Operation: "GET /api/v1/nothing"}, false},
	} {
		if got := len(Answer{Needs: []Need{c.need}}.NeededBy(builds)) > 0; got != c.want {
			t.Errorf("%s: needed %v, want %v", c.need, got, c.want)
		}
	}
}

func TestShapeIgnoresParameterNames(t *testing.T) {
	if Shape("GET /api/v1/public/{token}/x") != Shape("GET /api/v1/public/{share_token}/x") || Shape("GET /a/{b}") == Shape("GET /a/b") {
		t.Error(Shape("GET /api/v1/public/{token}/x"))
	}
}
