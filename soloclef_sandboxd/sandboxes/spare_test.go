package sandboxes

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// withSpare is a manager with its spare made.
func withSpare(t *testing.T, engine *fakeEngine, dir string) (*Manager, string) {
	t.Helper()
	m := newTestManagerIn(t, engine, dir)
	if err := m.fillSpare(context.Background()); err != nil {
		t.Fatal(err)
	}
	return m, m.spare.id
}

func (f *fakeEngine) state(id string) (name, state string, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.containers[id]
	if !ok {
		return "", "", false
	}
	return c.name, c.state, true
}

func claimFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// A spare is confined exactly as a container made for a thread with the
// same limits: the whole spec is the same but for the labels.
func TestASpareIsConfinedAsAMadeSandboxIs(t *testing.T) {
	engine := newFakeEngine()
	m, spareID := withSpare(t, engine, t.TempDir())
	other := Request{Kind: Thread, Key: "1", Account: "acct", NanoCPUs: testSpare.NanoCPUs, MemoryBytes: testSpare.MemoryBytes, IdleTTL: 10 * time.Minute, MaxPerAccount: 1}
	madeManager := newTestManager(t, engine)
	made, _, err := madeManager.Acquire(context.Background(), other)
	if err != nil {
		t.Fatal(err)
	}
	spareSpec, madeSpec := engine.containers[spareID].spec, engine.containers[made].spec
	if want := map[string]string{labelStack: "teststack", labelKind: "spare"}; !reflect.DeepEqual(spareSpec.Labels, want) {
		t.Errorf("the spare's labels %v, want %v", spareSpec.Labels, want)
	}
	spareSpec.Labels, madeSpec.Labels = nil, nil
	if !reflect.DeepEqual(spareSpec, madeSpec) {
		t.Errorf("the spare's spec differs from a made sandbox's:\n spare %+v\n  made %+v", spareSpec, madeSpec)
	}
	if name, state, _ := engine.state(spareID); !strings.HasPrefix(name, "teststack-sandbox-spare-") || state != "running" {
		t.Errorf("the spare is %q, %s", name, state)
	}
	if !m.SpareReady() {
		t.Error("the other manager's request took this one's spare")
	}
}

// The spare is nobody's until it is taken: no account counts it, the sweep
// never expires it, and no command or file reaches it by its id.
func TestASpareIsOutOfEveryonesReach(t *testing.T) {
	engine := newFakeEngine()
	m, spareID := withSpare(t, engine, t.TempDir())
	clock := time.Now()
	m.now = func() time.Time { return clock }
	ctx := context.Background()
	if m.Count() != 0 {
		t.Errorf("the registry counts the spare: %d", m.Count())
	}
	if _, err := m.Run(ctx, spareID, "true", time.Minute); !errors.Is(err, ErrGone) {
		t.Errorf("a command reached the spare: %v", err)
	}
	if err := m.WriteFile(ctx, spareID, "/workspace/x", strings.NewReader("x")); !errors.Is(err, ErrGone) {
		t.Errorf("a file reached the spare: %v", err)
	}
	if len(engine.execs) != 0 {
		t.Errorf("something ran in the spare: %v", engine.execs)
	}
	clock = clock.Add(24 * time.Hour)
	m.Sweep(ctx)
	if _, _, ok := engine.state(spareID); !ok || !m.SpareReady() {
		t.Error("the sweep removed the spare")
	}
	// An account at a limit of one, with a sandbox of other limits, still
	// has its one place: the spare took none of it.
	small := thread("1", "acct", 1)
	small.MemoryBytes = 1 << 30
	if _, _, err := m.Acquire(ctx, small); err != nil {
		t.Fatalf("the account's only place: %v", err)
	}
	if _, _, err := m.Acquire(ctx, thread("2", "acct", 1)); !errors.Is(err, ErrAccountFull) {
		t.Errorf("a second thread over the limit: %v", err)
	}
}

// A request whose limits are the spare's is given it: renamed for its
// thread, claimed on disk, counted against its account, and a new spare is
// asked for. It is given out once.
func TestTheSpareIsGivenToOneThread(t *testing.T) {
	engine := newFakeEngine()
	dir := t.TempDir()
	m, spareID := withSpare(t, engine, dir)
	ctx := context.Background()
	id, created, err := m.Acquire(ctx, thread("7", "acct", 1))
	if err != nil || !created || id != spareID {
		t.Fatalf("thread 7 got %s (created %v, %v), want the spare %s", id, created, err, spareID)
	}
	if name, _, _ := engine.state(id); name != "teststack-sandbox-thread-7" {
		t.Errorf("the claimed spare is named %q", name)
	}
	if files := claimFiles(t, dir); len(files) != 1 || files[0] != id+".json" {
		t.Errorf("claims %v", files)
	}
	if m.SpareReady() || len(m.spareWanted) != 1 {
		t.Errorf("after the claim: spare ready %v, asks %d", m.SpareReady(), len(m.spareWanted))
	}
	if _, err := m.Run(ctx, id, "true", time.Minute); err != nil {
		t.Errorf("a command in the claimed spare: %v", err)
	}
	// The thread's next request finds it; the account's limit counts it.
	if again, created, err := m.Acquire(ctx, thread("7", "acct", 1)); err != nil || created || again != id {
		t.Errorf("thread 7 again: %s, created %v (%v)", again, created, err)
	}
	if _, _, err := m.Acquire(ctx, thread("8", "acct", 1)); !errors.Is(err, ErrAccountFull) {
		t.Errorf("a second thread over the limit: %v", err)
	}
	// With no spare ready, the next thread gets a container made for it.
	made, created, err := m.Acquire(ctx, thread("9", "other", 1))
	if err != nil || !created || made == id {
		t.Fatalf("thread 9 with no spare: %s (%v)", made, err)
	}
	if engine.containers[made].spec.Labels[labelKind] != "thread" {
		t.Errorf("thread 9 is not a made sandbox: %v", engine.containers[made].spec.Labels)
	}
	// The next spare is a new container, never the one given out.
	if err := m.fillSpare(ctx); err != nil || m.spare.id == id {
		t.Fatalf("the next spare: %v", err)
	}
	// Removing the thread removes its claim.
	if err := m.Release(ctx, Thread, "7"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := engine.state(id); ok || len(claimFiles(t, dir)) != 0 {
		t.Errorf("after release: container left %v, claims %v", ok, claimFiles(t, dir))
	}
}

// A request with other limits gets a container made for it, and the spare
// waits for one that matches.
func TestARequestWithOtherLimitsGetsAMadeSandbox(t *testing.T) {
	engine := newFakeEngine()
	m, spareID := withSpare(t, engine, t.TempDir())
	ctx := context.Background()
	for name, change := range map[string]func(*Request){
		"more memory": func(r *Request) { r.MemoryBytes = 4 << 30 },
		"fewer CPUs":  func(r *Request) { r.NanoCPUs = 1e9 },
	} {
		request := thread(strings.ToLower(strings.ReplaceAll(name, " ", "-")), "acct", 5)
		change(&request)
		id, created, err := m.Acquire(ctx, request)
		if err != nil || !created || id == spareID {
			t.Fatalf("%s: %s (created %v, %v)", name, id, created, err)
		}
		if host := engine.containers[id].spec.HostConfig; host.Memory != request.MemoryBytes || host.NanoCPUs != request.NanoCPUs {
			t.Errorf("%s: made with %d/%d", name, host.NanoCPUs, host.Memory)
		}
	}
	if !m.SpareReady() || m.spare.id != spareID {
		t.Error("a request with other limits took the spare")
	}
}

// A spare of an earlier build of the image is not given out: the request
// gets a made sandbox of the image as it is now, and the spare is removed.
func TestASpareOfAnEarlierImageIsNotGivenOut(t *testing.T) {
	engine := newFakeEngine()
	m, spareID := withSpare(t, engine, t.TempDir())
	engine.image = "sha256:rebuilt"
	id, created, err := m.Acquire(context.Background(), thread("1", "acct", 1))
	if err != nil || !created || id == spareID {
		t.Fatalf("got %s (created %v, %v)", id, created, err)
	}
	if _, _, ok := engine.state(spareID); ok {
		t.Error("the stale spare was left")
	}
}

// A spare that cannot be claimed (here, its rename fails) is removed with
// its claim, and the request gets a made sandbox.
func TestASpareThatCannotBeClaimedIsRemoved(t *testing.T) {
	engine := newFakeEngine()
	dir := t.TempDir()
	m, spareID := withSpare(t, engine, dir)
	engine.renameErr = errors.New("the daemon refused")
	id, created, err := m.Acquire(context.Background(), thread("1", "acct", 1))
	if err != nil || !created || id == spareID {
		t.Fatalf("got %s (created %v, %v)", id, created, err)
	}
	if _, _, ok := engine.state(spareID); ok || len(claimFiles(t, dir)) != 0 {
		t.Errorf("left the spare %v, claims %v", ok, claimFiles(t, dir))
	}
	// A spare that died before it was taken fails the same way.
	engine.renameErr = nil
	if err := m.fillSpare(context.Background()); err != nil {
		t.Fatal(err)
	}
	dead := m.spare.id
	_ = engine.Remove(context.Background(), dead)
	if id, _, err := m.Acquire(context.Background(), thread("2", "acct", 2)); err != nil || id == dead {
		t.Errorf("with a dead spare: %s (%v)", id, err)
	}
}

// The sweep replaces a spare whose container stopped.
func TestADeadSpareIsReplaced(t *testing.T) {
	engine := newFakeEngine()
	m, spareID := withSpare(t, engine, t.TempDir())
	engine.containers[spareID].state = "exited"
	m.Sweep(context.Background())
	if m.SpareReady() || len(m.spareWanted) != 1 {
		t.Fatalf("a dead spare is still the spare (asks %d)", len(m.spareWanted))
	}
	if _, _, ok := engine.state(spareID); ok {
		t.Error("the dead spare was left")
	}
	if err := m.fillSpare(context.Background()); err != nil || m.spare.id == spareID {
		t.Errorf("the replacement: %v", err)
	}
}

// A failure to make a spare is retried with a growing wait, never stops
// anything, and requests meanwhile get made sandboxes.
func TestMakingASpareIsRetried(t *testing.T) {
	engine := newFakeEngine()
	engine.imageErr = errors.New("the daemon is busy")
	m := newTestManager(t, engine)
	m.retryFirst, m.retryMost = time.Millisecond, 4*time.Millisecond
	tries := make(chan error, 64)
	m.spareTried = func(err error) { tries <- err }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { m.KeepSpare(ctx); close(done) }()
	m.wantSpare()
	for range 4 {
		if err := <-tries; err == nil {
			t.Fatal("a spare was made while the daemon failed")
		}
	}
	if _, created, err := m.Acquire(ctx, thread("1", "acct", 1)); err != nil || !created {
		t.Fatalf("a request while the spare fails: %v", err)
	}
	engine.mu.Lock()
	engine.imageErr = nil
	engine.mu.Unlock()
	for err := range tries {
		if err == nil {
			break
		}
	}
	if !m.SpareReady() {
		t.Fatal("no spare after the daemon recovered")
	}
	cancel()
	<-done
}

// A restart takes a claimed spare back as its thread's sandbox, with its
// account and time to live; a spare nobody was given is never handed out by
// the new start, and is removed once the new start's own spare runs.
func TestARestartAdoptsClaimedSparesAndRetiresTheRest(t *testing.T) {
	engine := newFakeEngine()
	dir := t.TempDir()
	first, claimedID := withSpare(t, engine, dir)
	ctx := context.Background()
	request := thread("7", "acct", 1)
	request.IdleTTL = 3 * time.Minute
	if id, _, err := first.Acquire(ctx, request); err != nil || id != claimedID {
		t.Fatalf("claim: %s (%v)", id, err)
	}
	if err := first.fillSpare(ctx); err != nil {
		t.Fatal(err)
	}
	unclaimed := first.spare.id
	// An extra spare (as two starts racing might leave), a stopped one,
	// and a claim whose container is gone.
	extra, _ := engine.Create(ctx, "teststack-sandbox-spare-extra", first.spec(testSpare, first.spareLabels()))
	_ = engine.Start(ctx, extra)
	stopped, _ := engine.Create(ctx, "teststack-sandbox-spare-stopped", first.spec(testSpare, first.spareLabels()))
	if err := first.claims.save("gone-1", claim{Kind: Thread, Key: "5", Account: "acct", IdleTTLSeconds: 600}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".half-written"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	restarted := newTestManagerIn(t, engine, dir)
	clock := time.Now()
	restarted.now = func() time.Time { return clock }
	if err := restarted.Adopt(ctx); err != nil {
		t.Fatal(err)
	}
	if restarted.Count() != 1 || restarted.SpareReady() || len(restarted.spareWanted) != 1 {
		t.Fatalf("adopted %d, spare ready %v", restarted.Count(), restarted.SpareReady())
	}
	if id, created, err := restarted.Acquire(ctx, thread("7", "acct", 1)); err != nil || created || id != claimedID {
		t.Errorf("thread 7 after the restart: %s, created %v (%v)", id, created, err)
	}
	if _, _, err := restarted.Acquire(ctx, thread("8", "acct", 1)); !errors.Is(err, ErrAccountFull) {
		t.Errorf("the claimed spare does not count against its account: %v", err)
	}
	if _, _, ok := engine.state(stopped); ok {
		t.Error("the stopped spare was left")
	}
	if files := claimFiles(t, dir); len(files) != 1 || files[0] != claimedID+".json" {
		t.Errorf("claims after the restart: %v", files)
	}
	// The earlier start's spares are kept until the new one runs, and the
	// next thread is not given one of them.
	other, _, err := restarted.Acquire(ctx, thread("9", "other", 1))
	if err != nil || other == unclaimed || other == extra {
		t.Errorf("thread 9 was given an earlier start's spare: %s (%v)", other, err)
	}
	for _, id := range []string{unclaimed, extra} {
		if _, _, ok := engine.state(id); !ok {
			t.Errorf("%s was removed before a new spare ran", id)
		}
	}
	if err := restarted.fillSpare(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{unclaimed, extra} {
		if _, _, ok := engine.state(id); ok {
			t.Errorf("%s was left after the new spare ran", id)
		}
	}
	// The time to live is the claim's: three minutes from now.
	clock = clock.Add(2 * time.Minute)
	restarted.Sweep(ctx)
	if _, _, ok := engine.state(claimedID); !ok {
		t.Fatal("expired before its time to live")
	}
	clock = clock.Add(2 * time.Minute)
	restarted.Sweep(ctx)
	if _, _, ok := engine.state(claimedID); ok || len(claimFiles(t, dir)) != 0 {
		t.Errorf("after its time to live: left %v, claims %v", ok, claimFiles(t, dir))
	}
}

// A crash between writing the claim and renaming the spare leaves a spare
// with a claim and its spare name: the next start renames it for its thread.
func TestAClaimWithoutItsNameIsNamedAtStart(t *testing.T) {
	engine := newFakeEngine()
	dir := t.TempDir()
	first, spareID := withSpare(t, engine, dir)
	if err := first.claims.save(spareID, claim{Kind: Thread, Key: "3", Account: "acct", IdleTTLSeconds: 600}); err != nil {
		t.Fatal(err)
	}
	restarted := newTestManagerIn(t, engine, dir)
	if err := restarted.Adopt(context.Background()); err != nil {
		t.Fatal(err)
	}
	if name, _, _ := engine.state(spareID); name != "teststack-sandbox-thread-3" {
		t.Errorf("named %q", name)
	}
	if id, created, err := restarted.Acquire(context.Background(), thread("3", "acct", 1)); err != nil || created || id != spareID {
		t.Errorf("thread 3: %s, created %v (%v)", id, created, err)
	}
}

// Many requests at once, for new threads, the same thread, and accounts at
// their limits, while spares are made: every spare goes to one thread,
// every thread has one container, and the limits hold. Run with -race.
func TestConcurrentRequestsShareNoSpare(t *testing.T) {
	engine := newFakeEngine()
	engine.createDelay = time.Millisecond
	dir := t.TempDir()
	m := newTestManagerIn(t, engine, dir)
	m.retryFirst, m.retryMost = time.Millisecond, time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.KeepSpare(ctx)
	m.wantSpare()

	const accounts, threads = 6, 8
	type outcome struct {
		thread string
		id     string
		err    error
	}
	results := make(chan outcome, accounts*threads*2)
	var wg sync.WaitGroup
	for a := range accounts {
		for k := range threads {
			// Each thread is asked for twice at once.
			for range 2 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					request := thread(fmt.Sprintf("t%d-%d", a, k), fmt.Sprintf("acct-%d", a), 3)
					request.MaxWait = 50 * time.Millisecond
					id, _, err := m.Acquire(ctx, request)
					results <- outcome{request.Key, id, err}
				}()
			}
		}
	}
	wg.Wait()
	close(results)
	byThread, byID := map[string]string{}, map[string]string{}
	for r := range results {
		if r.err != nil {
			if !errors.Is(r.err, ErrAccountFull) {
				t.Errorf("thread %s: %v", r.thread, r.err)
			}
			continue
		}
		if have, ok := byThread[r.thread]; ok && have != r.id {
			t.Errorf("thread %s got two containers: %s and %s", r.thread, have, r.id)
		}
		if owner, ok := byID[r.id]; ok && owner != r.thread {
			t.Errorf("container %s went to threads %s and %s", r.id, owner, r.thread)
		}
		byThread[r.thread], byID[r.id] = r.id, r.thread
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	perAccount := map[string]int{}
	claimed := 0
	for _, entry := range m.byID {
		perAccount[entry.account]++
		if entry.claimed {
			claimed++
		}
	}
	for account, n := range perAccount {
		if n > 3 {
			t.Errorf("%s holds %d sandboxes, over its limit of 3", account, n)
		}
	}
	if files := claimFiles(t, dir); len(files) != claimed {
		t.Errorf("%d claims for %d claimed spares", len(files), claimed)
	}
	if m.spare != nil {
		if _, taken := m.byID[m.spare.id]; taken {
			t.Error("the ready spare is also a thread's")
		}
	}
	t.Logf("%d sandboxes, %d of them claimed spares", len(m.byID), claimed)
}

// Requests racing for one ready spare: exactly one of them is given it, in
// every round, and the rest get containers made for them. The spare is
// made by the test between rounds (as KeepSpare would), so each round has
// exactly one. Run with -race.
func TestOneSpareGoesToOneOfManyRequests(t *testing.T) {
	engine := newFakeEngine()
	dir := t.TempDir()
	m := newTestManagerIn(t, engine, dir)
	ctx := context.Background()
	const rounds, racers = 20, 6
	seen := map[string]bool{}
	for round := range rounds {
		if err := m.fillSpare(ctx); err != nil {
			t.Fatal(err)
		}
		spareID := m.spare.id
		ids := make([]string, racers)
		var wg sync.WaitGroup
		for i := range racers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				id, _, err := m.Acquire(ctx, thread(fmt.Sprintf("r%d-%d", round, i), fmt.Sprintf("acct-%d", i), rounds))
				if err != nil {
					t.Error(err)
				}
				ids[i] = id
			}()
		}
		wg.Wait()
		given := 0
		for _, id := range ids {
			if seen[id] {
				t.Fatalf("round %d: container %s was given out twice", round, id)
			}
			seen[id] = true
			if id == spareID {
				given++
			}
		}
		if given != 1 || m.SpareReady() {
			t.Fatalf("round %d: the spare went to %d requests (one still ready: %v)", round, given, m.SpareReady())
		}
	}
	if files := claimFiles(t, dir); len(files) != rounds {
		t.Errorf("%d claims for %d rounds", len(files), rounds)
	}
}
