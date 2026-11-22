package broker

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

const (
	// MinVisibilityWindow is the shortest visibility window accepted: an
	// hour (kombu's own default), so a claim that misses a few renewals
	// is not restored under a job that is still running.
	MinVisibilityWindow = 3600 * time.Second

	// HardTimeLimit is the longest any job may run: eight hours.
	HardTimeLimit = 28800 * time.Second
)

var (
	// ErrNoQueues is the safe default made loud: a worker that was not told
	// which queues to take takes none.
	ErrNoQueues = errors.New("broker: no queues configured")

	// ErrNoQueueLimit refuses a queue with no concurrency limit rather than
	// inventing one.
	ErrNoQueueLimit = errors.New("broker: queue has no concurrency limit")

	// ErrQueueLimitBelowClassSum refuses limits that cannot all hold: a queue
	// smaller than the classes routed to it is a limit that never applies.
	ErrQueueLimitBelowClassSum = errors.New("broker: queue limit below the sum of the task classes it carries")

	// ErrVisibilityWindowTooShort refuses a window short enough to restore a
	// message whose job is still running after a few missed renewals.
	ErrVisibilityWindowTooShort = errors.New("broker: visibility window shorter than the one-hour minimum")

	// ErrPopTimeoutTooShort refuses a BRPOP block Redis cannot express, which
	// would silently become one second.
	ErrPopTimeoutTooShort = errors.New("broker: pop timeout below BRPOP's one-second resolution")
)

// Config is everything the consumer needs to know. Nothing is inferred from
// the broker: a queue is consumed only because it is named here.
type Config struct {
	// Queues this worker consumes, in the order they are first polled.
	// Empty is the default and means consume nothing.
	Queues []string

	// QueueConcurrency caps how many of a queue's messages run at once. Every
	// queue in Queues must appear here.
	QueueConcurrency map[string]int

	// TaskConcurrency caps one task name across all queues. A task absent
	// here is bounded only by its queue, which is why the queue limit should
	// be at least the sum of the class limits the queue carries.
	TaskConcurrency map[string]int

	// TaskQueue names the queue each limited task class is routed to
	// (soloclef_celery/routing), which is what makes the rule above
	// checkable rather than a note. A class with a limit but no entry here is
	// taken as carried by whichever queue delivers it.
	TaskQueue map[string]string

	// VisibilityWindow is how long an unacked message stays this worker's
	// before any worker may restore it. It must be at least
	// MinVisibilityWindow.
	VisibilityWindow time.Duration

	// RenewInterval is how often an in-flight message's claim is refreshed, so
	// a job legitimately running for hours is never mistaken for a lost one.
	RenewInterval time.Duration

	// RestoreInterval is how often this worker looks for messages whose claim
	// went stale — the only thing that makes a message a dead worker took
	// visible again.
	RestoreInterval time.Duration

	// PopTimeout is the BRPOP block, which also bounds how quickly a shutdown
	// or a freed slot is noticed. BRPOP's timeout is whole seconds, so this
	// must be at least one — kombu's brpop_timeout is 1 for the same reason.
	PopTimeout time.Duration

	// DeferredRetryDelay is how long a queue is left alone after a message was
	// put back because its task class was full, so a full class cannot spin.
	DeferredRetryDelay time.Duration

	// ShutdownGrace is how long in-flight work is given to finish before the
	// worker cuts it off: the drain a deploy waits through.
	//
	// What it should be depends on the work the process runs, so the
	// default suits the indexer's (a document is parsed and embedded in
	// seconds) and the worker's deployment sets its own, from the lengths of
	// the videos it makes (docker/docker-compose.go.yml says why). The stop
	// ends as soon as nothing is running, so a long grace costs a deploy
	// nothing unless work is in flight. Work it does cut off is not lost: a
	// video gives its attempt back to the queue and is made again by the
	// next worker, a podcast carries on from the lines already voiced.
	ShutdownGrace time.Duration

	// HandBack is how long a stopping worker waits, once ShutdownGrace is
	// over, for the jobs it cut off to give their work back: a guarded
	// UPDATE of the job's row and a push of its message to Redis, each
	// bounded by seconds of its own (videojob.Job.conclude,
	// Consumer.putBack). A stop_grace_period that must outlast this process
	// is at least ShutdownGrace plus HandBack.
	HandBack time.Duration

	// Name identifies this worker in its log lines.
	Name string
}

// DefaultConfig is every setting but the queues, which default to none.
func DefaultConfig() Config {
	return Config{
		Queues:           nil,
		QueueConcurrency: map[string]int{},
		TaskConcurrency:  map[string]int{},
		TaskQueue:        map[string]string{},

		// One hour longer than the 8h hard limit, so a job that runs to its
		// limit is never restored under itself.
		VisibilityWindow:   HardTimeLimit + time.Hour,
		RenewInterval:      5 * time.Minute,
		RestoreInterval:    100 * time.Second,
		PopTimeout:         time.Second,
		DeferredRetryDelay: time.Second,
		// Thirty seconds is long enough for the indexer's documents, the
		// work of the one process that keeps this default; the worker's
		// deployment sets a grace that fits its videos (ShutdownGrace).
		ShutdownGrace: 30 * time.Second,
		// The two writes of a job giving its work back, with room.
		HandBack: 10 * time.Second,
	}
}

// Validate refuses a configuration that would consume unsafely rather than
// correcting it.
func (c Config) Validate() error {
	if len(c.Queues) == 0 {
		return ErrNoQueues
	}
	for _, queue := range c.Queues {
		if c.QueueConcurrency[queue] < 1 {
			return fmt.Errorf("%w: %s", ErrNoQueueLimit, queue)
		}
	}
	for task, limit := range c.TaskConcurrency {
		if limit < 1 {
			return fmt.Errorf("broker: task %s has concurrency %d", task, limit)
		}
	}
	if err := c.validateQueueSizing(); err != nil {
		return err
	}
	if c.VisibilityWindow < MinVisibilityWindow {
		return fmt.Errorf("%w: %v < %v", ErrVisibilityWindowTooShort, c.VisibilityWindow, MinVisibilityWindow)
	}
	if c.RenewInterval <= 0 || c.RenewInterval >= c.VisibilityWindow {
		return fmt.Errorf("broker: renew interval %v does not fit the %v window", c.RenewInterval, c.VisibilityWindow)
	}
	if c.ShutdownGrace < 0 || c.HandBack <= 0 {
		return fmt.Errorf("broker: shutdown grace %v and hand-back %v must be a duration and a positive one", c.ShutdownGrace, c.HandBack)
	}
	if c.RestoreInterval <= 0 {
		return errors.New("broker: restore interval must be positive")
	}
	if c.PopTimeout < time.Second {
		return fmt.Errorf("%w: %v", ErrPopTimeoutTooShort, c.PopTimeout)
	}
	return nil
}

// validateQueueSizing checks each queue against the classes routed to it. The
// sum, not the maximum: the queue slot is taken before the class slot, so a
// queue that cannot hold every class at its limit is a queue where one class
// can shut the others out.
func (c Config) validateQueueSizing() error {
	carried := map[string]int{}
	for task, queue := range c.TaskQueue {
		limit, limited := c.TaskConcurrency[task]
		if !limited {
			continue
		}
		if !slices.Contains(c.Queues, queue) {
			return fmt.Errorf("broker: task %s is routed to %s, which this worker does not consume", task, queue)
		}
		carried[queue] += limit
	}
	for queue, sum := range carried {
		if limit := c.QueueConcurrency[queue]; limit < sum {
			return fmt.Errorf("%w: %s allows %d but carries classes summing to %d",
				ErrQueueLimitBelowClassSum, queue, limit, sum)
		}
	}
	return nil
}
