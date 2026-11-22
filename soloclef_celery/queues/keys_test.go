package queues

import (
	"reflect"
	"testing"
)

// A queue is not one Redis list. Kombu splits it into one list per priority
// step, the unsuffixed name being step 0, so a consumer that reads only the
// bare name would silently ignore anything published at a priority — and a
// producer that wrote only the bare name would be invisible to a consumer
// reading a priority list.
func TestKeyMatchesKombusPriorityLists(t *testing.T) {
	cases := []struct {
		priority int
		want     string
	}{
		{0, "notes.heavy"},
		{3, "notes.heavy\x06\x163"},
		{6, "notes.heavy\x06\x166"},
		{9, "notes.heavy\x06\x169"},
		{4, "notes.heavy\x06\x163"},  // rounded down to its step
		{99, "notes.heavy\x06\x169"}, // clamped to the last step
		{-1, "notes.heavy\x06\x169"}, // kombu's negative index wraps to the last step
	}
	for _, c := range cases {
		if got := Key("notes.heavy", c.priority); got != c.want {
			t.Errorf("Key(priority %d) = %q, want %q", c.priority, got, c.want)
		}
	}
}

func TestKeysCoverEveryPriorityHighestFirst(t *testing.T) {
	want := []string{"notes", "notes\x06\x163", "notes\x06\x166", "notes\x06\x169"}
	if got := Keys("notes"); !reflect.DeepEqual(got, want) {
		t.Errorf("Keys = %q", got)
	}
}

func TestQueueOfStripsThePrioritySuffix(t *testing.T) {
	if got := QueueOf("notes.heavy\x06\x166"); got != "notes.heavy" {
		t.Errorf("QueueOf = %q", got)
	}
	if got := QueueOf("notes.heavy"); got != "notes.heavy" {
		t.Errorf("QueueOf = %q", got)
	}
}
