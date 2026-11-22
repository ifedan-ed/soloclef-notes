// The task-queue wire format (Celery's protocol 2 on kombu's Redis layout),
// shared by every service that publishes or consumes a task.
//
// It is a module of its own, required with a relative replace by each of
// them, because they all have to write the same bytes and a second copy of
// this code is a second spelling (soloclef_celery/AGENTS.md).
//
// It has no dependencies, on purpose: the API and the worker reach Valkey
// with different clients (go-redis and valkey-go), so putting a Redis call in
// here would make one of them carry the other's. The one call a producer
// needs is a one-method interface each satisfies in five lines
// (produce.Broker).
module git.danvics.com/danvics/soloclef/soloclef_celery

go 1.24.4
