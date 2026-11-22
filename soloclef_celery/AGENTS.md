# soloclef_celery

The task-queue wire format in Go: Celery's protocol 2 envelope, held in
Valkey the way kombu's Redis transport holds it. Required by `soloclef_api`,
`soloclef_worker` and the shared modules that publish tasks; it serves no
process of its own. Nearest `AGENTS.md` wins; the root one owns organisation
and TDD.

## Why this format

Every producer and the one consumer are Go, and they agree on this envelope.
It is Celery's because every message already queued, scheduled for later or
held in the unacked registry is written in it: a different shape would be a
migration that both ends had to read in both forms for its duration. The
spelling is pinned byte for byte by the tests, so one call always publishes
the same bytes whichever service sends it.

## Why it is a module and not a package

The API publishes the background work its writes owe, and the worker
publishes its own schedules and follow-up tasks and consumes everything. A
second copy of the encoder is a second spelling, and the whole point is that
there is one. `internal` cannot be shared across modules, so this is a module,
required with a relative `replace` from each user rather than a tagged
version: all are deployed from this checkout, and a tag would let them publish
different bytes for the length of a version bump.

## Layout

| Path | Role |
|------|------|
| `celery` | Protocol 2: the envelope in and out, with the JSON spelled as Python's `json.dumps` spells it and the `argsrepr` headers as Python's `repr`. No I/O. |
| `queues` | The Valkey list keys a queue's work is held in, one per priority step. |
| `monotonic` | `CLOCK_MONOTONIC`, the clock `soloclef.enqueued_at_ns` is in. |
| `routing` | Which queue a task goes on: the heavy queue for the long generation jobs, the default queue for everything else. |
| `produce` | Putting a task on a queue: the ids, the routing, this app's two headers (`soloclef_log_context`, `soloclef.enqueued_at_ns`), `countdown`, `expires`, the limits, and one `LPUSH`. |

## Do not

- Do not add a dependency. The API and the worker reach Valkey with different
  clients (valkey-go and go-redis), and the one call a producer makes is
  `produce.Broker` — one method, satisfied in five lines on either side. A
  Redis client here would make one carry the other's.
- Do not change a spelling on judgement. Every field, every separator and
  every header written `null` is in the captured envelope the tests hold
  (`celery/message_test.go`, `celery/publish_test.go`), and a message already
  queued was written in this spelling and must still be read.
- Do not rename `soloclef.enqueued_at_ns` or the queue names casually. They
  are wire names: they are on every queued message and in every deployment's
  settings (`SOLOCLEF_GO_CELERY_DEFAULT_QUEUE`). A renamed stamp header costs
  only the timing of messages queued before the deploy; a renamed queue
  strands every message on the old one.
- Do not add a Celery option this app does not use. `expires` as a datetime,
  chains, callbacks, `shadow` and a non-empty exchange are each absent on
  purpose: nothing publishes them and nothing would read them.

## Commands

```bash
cd soloclef_celery && go test ./...
cd soloclef_celery && go vet ./... && gofmt -l .
```
