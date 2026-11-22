package deliverablejobs

import (
	"context"

	"git.danvics.com/danvics/soloclef/soloclef_api/internal/celeryqueue"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/deliverables"
)

// PublishVideo puts a queued video's message on the API's task queue: the
// one message every process sends for a video (deliverables.VideoMessage), with
// the API's (empty) log context added: the job is not tied to the request
// that asked for it, which may be long gone by a retry.
//
// It is here and not beside the message because the queue is the API's:
// the worker publishes the same message through its own producer.
func PublishVideo(queue celeryqueue.Enqueuer) func(ctx context.Context, jobID int64, taskID string) error {
	return func(ctx context.Context, jobID int64, taskID string) error {
		message := deliverables.VideoMessage(jobID, taskID)
		message.Context = celeryqueue.LogContextFor("", "")
		_, err := queue.Enqueue(ctx, message)
		return err
	}
}
