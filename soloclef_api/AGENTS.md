# soloclef_api

Soloclef's HTTP API: every route under `/api/v1`, `/auth` and `/users`, the
chat included, in one Go process (`cmd/api`). The proxy (`docker/proxy-go`)
sends it those prefixes and nothing else. Nearest `AGENTS.md` wins; the root one
owns organisation and TDD.

## Why it is Go

The API has to serve many concurrent users from few replicas: the cost of an
idle connection is a goroutine, and replicas are cheap. Nothing is forwarded
to another process: a credential nothing here can verify is a 401, and a
body that is not JSON is refused here (`internal/requestbody`).

## The rule

**Implement what the product needs, and make it good.**

- **Keep the contracts clients actually read.** The JSON field names and shapes
  the web and mobile apps consume (installed phone builds included), the
  error envelope's shape (`{"error":{code,message,status,request_id,...}}`),
  the request id, and the chat stream protocol (the Vercel AI SDK data stream
  the web app speaks). Those are interfaces; changing one means changing its
  client in the same commit, and checking the installed builds
  (`internal/installedbuilds`).
- **Fix what is wrong when you meet it.** A list with no `ORDER BY` gets one.
  A write that checks no state checks it. A route that leaks a credential, an
  email address or ciphertext does not. A route missing a gate gets the gate.
  One bad row does not 500 a whole list. Say what you improved in the commit.
- **Test intended behaviour with ordinary tests.** Table-driven HTTP tests
  with hand-written cases, and the opt-in real-database tests.
- **A route is done when it does what the product needs and its tests pass.**

Some packages below pin exact wire and stored formats (number and datetime
spellings, key order, which of a repeated query value is read, which 500s
carry CORS headers). They are kept because clients and stored rows depend on
them; new work should not add more of them, and they can be simplified where
no client or row depends on the detail.

| Path | Role |
|------|------|
| `internal/wirejson` | The JSON writer every answer goes through: insertion order, no HTML escaping, both datetime spellings (`+00:00` and `Z`) and the three float renderings clients and stored rows already carry — the shortest form (`DecimalFloat`), the `repr`-style form, and the spaced text of a `json` column (`MarshalColumn`). Which one an answer uses is fixed per route. The package name is historical. |
| `internal/errorenvelope` | The error envelope every refusal wears, and the 422 with its per-field failures. |
| `internal/errorrelay` | `GET /api/v1/errors` and `POST /api/v1/errors/{web,app}`: the website's and the app's error reports, checked (the site's Origin, the app's `X-Soloclef-Client: app`), capped at 200 KB, counted in the limiter's counter (20 per client in 10 minutes, 300 an hour in all), scrubbed (`soloclef_errorreports/redact`) and forwarded to the collector with a DSN the clients never see. Nil relays (reports off) answer 404. The API's own ERROR lines, a request's panic included (`cmd/api/panics.go`), are reported by `soloclef_errorreports/servererrors`. |
| `internal/requestcontext` | `X-Request-ID` and the access line. |
| `internal/corsmirror` | The CORS headers for a simple request from an allowed origin, written when the response **starts** rather than before the handler runs, because an uncaught 500 carries none (`Suppress`). No preflight is answered. |
| `internal/principal` | Who a request is: an API key (how scripts and AI agents connect) or this app's own session token (bearer or cookie), in a fixed order with its fall-throughs. A token naming an issuer is never one of this app's, and is a 401 without trying the cookie. |
| `internal/oidc` | The single sign-on provider's side of an ID token: discovery, JWKS with rotation and its cooldown, and the signature, issuer, audience and time checks. A provider that cannot be read is `ErrProviderUnavailable`, never a bad token. The sign-in flow itself is `internal/oidcsignin`. |
| `internal/ratelimit` | The per-client request counter, in Valkey, so a client's budget is one budget across every replica. |
| `internal/signintries` | Wrong passwords counted per account before any is hashed, with growing waits (a day at most, never a lock), in one Valkey script per try so tries sent at once are held to the cap; an unknown bucket per account and a lenient one per (account, known device). Valkey away refuses, never lets through. |
| `internal/knowndevice` | The signed known-device token (cookie on the web, a token the phone keeps): a random device id and HMAC tags of the accounts signed in on it, keys derived from the session secret, no personal data. |
| `internal/requestnumber` | The lax whole-number reading of a parameter (`1_000`, `1.0` and surrounding whitespace are accepted) and the 422 it raises. It also says which of a repeated query parameter's values is read: the **last**, not `url.Values.Get`'s first. |
| `internal/pathguard` | How a path is read before any route runs, where Go's `ServeMux` would read it differently: an escaped slash (`a%2Fb`) is two segments, and a path with an empty segment that would reach a served route is the bare 404 rather than ServeMux's 301. Two halves. A route asks `Unroutable` about its own parameters, answers `WriteRouterNotFound` — the bare 22-byte `{"detail":"Not Found"}`, which keeps its CORS headers — and reads them through `ValidUTF8Param`. And `Guard` stands in front of the whole mux in `cmd/api`, because a handler cannot stop a redirect and a route behind the gate cannot answer before the gate's 401; it touches only a path the two readings disagree about, and decides against the served routes alone. Every served route is held to the guard's rules in `cmd/api/router_test.go`; what it deliberately leaves alone (a trailing slash, a dot where no parameter is) is listed on `Guard`. The package name is historical. |
| `internal/requestbody` | A JSON body read the lax way clients rely on, **including a datetime** (`moment.go`): the field order failures are reported in, the length and type messages, the lax bool and int, a string enum's refusal, and a partial update's "was this field mentioned at all". A body that is not JSON — or one carrying an unpaired surrogate escape — is refused by `Middleware` before the route and before the credential: the 422 envelope with `JSON decode error` at `body`, or a 400 for bytes that are not UTF-8 or a body that did not arrive. |
| `internal/csrforigin` | A cookie-authenticated write from a foreign origin is refused; the routes that write the session are checked even without the cookie. |
| `internal/database` | The pool, and the transaction seam every write runs in — including `Effects`, which fires a side effect only after a commit. |
| `internal/posthogcapture` | The queue and the batch envelope PostHog's capture endpoint accepts, shared by every event the API sends. |
| `internal/routeanalytics` | A route's own product event, as against the gated-request middleware's. |
| `internal/activitysummary` | The summary of the caller's own activity log over a recent window: `GET /api/v1/logs/summary`. |
| `internal/artifacts` | All thirteen routes of the Studio's artifacts, under `/api/v1/artifacts`, each statement naming the owner: the list, the video payload, the delete, the manifest, the three byte streams (download, a file's content, slide audio; Range and 206) and the six flashcard and quiz state writes, which read the deck or quiz through `internal/filestore` and remember it once read (`StudyFiles`; safe because every artifact file key carries a fresh uuid). The package comment lists what each group guarantees. Tested by ordinary table tests and the opt-in database test. |
| `internal/accesstokens` | The caller's own API keys: the create (with the key's scope), the list, the revoke that owes a PostHog event, and `GET /api/v1/pats/current`, where a key reads its own scope. |
| `internal/apikeyscopes` | What an API key may do: all access, or read only or read and write with named tool groups. Each group opens the routes its MCP tools call; the guard inside the gate refuses a limited key every other route with a 403. |
| `internal/celeryqueue` | The queue the API enqueues background work on for the worker: which Valkey, which default queue, and the log context a task carries. The message format itself (Celery's protocol) is `soloclef_celery`, shared with the worker. |
| `internal/documentdeletion` | `DELETE /api/v1/documents/{document_id}`: the first write that enqueues. Mark, commit, enqueue, and put the marker back if the enqueue fails. |
| `internal/activitylogs` | The four single-entry routes of the account's activity log: the read and the three writes. Every statement names the owner, so another account's entry is the same 404 as one never written. |
| `internal/markdownmemory` | An account's own memory document: three routes, which accept any text a person types (text outside a `## ` heading is kept under `## Notes`), and the stricter save the chat's memory tool uses. A write re-renders the document, so the slice carries its own whitespace, line-break and ISO-date rules (`memory_text.go`, `isodate.go`), wider than Go's standard library and pinned by tests. |
| `internal/fractionalindex` | The fractional-indexing algorithm (`generate_key_between`, as the `fractional_indexing` library writes it), which is where a folder's `position` comes from. Held to that library's own answers for 676 pairs, because stored positions were made by it; it indexes **code points**, not bytes. |
| `internal/folders` | The document browser's folder tree, the list beside it, and the two document moves. It carries the one task message with a keyword argument, and the one domain event the API publishes. |
| `internal/eventstream` | Domain events on a Redis Stream, each belonging to one account (`user_id`). `document.entered_folder` is the one event so far; `internal/folders` decides whether a move owes it and `cmd/api` adapts the two. |
| `internal/prompts` | An account's own prompt library: list, create, update, delete, the caller's id in every predicate. Nothing is shared: the community shelf, its copy route and the `is_public` column were removed on 2026-11-13, and no answer names `is_public`. |
| `internal/publiclinks` | The caller's own public links to Studio outputs: `GET /api/v1/snapshots` (one statement, which reads one key of each frozen copy and not the copy) and `DELETE /api/v1/snapshots/{snapshot_id}` (one guarded DELETE). Both name the owner; another account's link is the same 404 as one never made. The paths and the list's chat-era keys stay because installed apps call and parse them. Tested by table tests and the opt-in database test. |
| `internal/trimspace` | The one definition of whitespace for text that is stripped before it is stored: the Unicode White_Space property **plus** the four C0 separators U+001C–U+001F, which `strings.TrimSpace` is not. Two slices need it — a memory document and a rule's permission. The package name is historical. |
| `internal/accountprofile` | The caller's own account: the read any credential may make, the profile update that refuses every field it does not declare, and the delete that deactivates the account, ends every sign-in, enqueues the erasure and clears the two session cookies — the only route of the API that writes a `Set-Cookie`. |
| `internal/notes` | The documents a person writes rather than uploads: `POST`, `GET /api/v1/notes` and `DELETE /api/v1/notes/{note_id}`, every statement naming the owner. The create writes the `documents` row and the `notes` row beside it in one transaction. The one-kind notes design the `notes` table was made for is a later piece of work. |
| `internal/agentrules` | Which tools ask first: every tool runs without asking, and a person marks single tools "ask first" (two routes, a session to change a mark, no feature flag). The chat reads a mark at each call; "always allow" on a card takes it off. |
| `internal/documents` | The reads about one document and about all of the caller's documents, and the restore: a cited chunk's document (`GET /api/v1/chunks/{chunk_id}/document`, not under `/documents/`, where `net/http` could not hold it beside `/documents/{document_id}/chunks`), a document's chunks, its versions, one version and the restore, the status poll, the counts by type and the title search. The restore always **adds** a version, so every restore runs both clean-ups, which can delete the very version being restored; and its enqueue is after the commit. The title search needs `pg_trgm`. |
| `internal/publicshare` | A Studio output's public link, the only thing that can be shared (2026-11-13): the owner's create (`POST .../studio/outputs/{output_id}/public-link`) and what a stranger holding the token reads, the page and the artifact's files. The three reads have **no caller** — the token is the whole of the authorisation — so `cmd/api` mounts them outside the gate and inside the rate limiter (`publicRoutes()`). Every statement starts at the token and reaches only an artifact the link lists and its owner owns; the page sends the frozen text without source chips and never a notebook, output or account id. Tested by table tests and the opt-in database test. |
| `internal/modelconnections` | The providers, which are a constant; the caller's own connections with their models; and making, changing, removing and testing a connection (`write_routes.go`), which is an administrator's in a session. Every statement names the owner. The key is sealed before it is stored (`keyseal.go`: AES-256-GCM under the deployment's secret, bound to its owner), **never answered**, and read by exactly two statements, the tests', which hand it to the model proxy (`proxy_probe.go`). A test goes through the proxy like every other model call; no provider is called from here. An update keeps `extra`'s two credential bags unless it names them, because they are never answered and so cannot be sent back. |
| `internal/modelchoices` | Which model does each of an account's jobs other than chat, by the name the model proxy lists it under, in the chat model's shape: `quick-model`, `studio-model`, `model-roles` (vision and image) and `llm-setup-status`, all under `/api/v1/users/me`. One row of `user_models` per purpose; no row is the default, which each answer names. No fallback model: a withdrawn model is said, not replaced. The package comment lists who reads each purpose. |
| `internal/instructionslint` | `POST /api/v1/system-instructions/lint`: warnings about chat instructions before they are saved. Fixed patterns always; a reading by the account's quick model through the proxy when asked, bounded to seconds. When the model cannot be had the patterns are answered alone and `model_checked` is false. |
| `internal/searchconnectors` | An account's connections and MCP servers: the two lists, one of each, the `enabled` switch, both removals and the two trusted-tool edits. Every statement names the owner. The lists are ordered by name, then id. A stored credential is never answered; every change to an account's MCP servers moves its counter in Valkey (`internal/chat/mcptools`). |
| `internal/notebooks` | Nine routes: a notebook's own row (list, create, read, delete, pin, unpin) and the account's edits of the report templates. Every statement names the owner and each write is one guarded statement; a pin is `notebooks.featured_at`. A notebook's notes are no longer here (a note is a document, `internal/notes`). `cmd/api` takes its route and body lists from `Served()` and `WithBodies()`, and wraps `SearchPrecedence` outside the gate. |
| `internal/podcasts` | Five of the eleven podcast routes: the detail, the three transitions that need neither a model nor the billing ledger (approve the brief, regenerate, revert), and the delete. A transition is written only from the status it was decided on, so two that race cannot both enqueue a draft. |
| `internal/presencebeat` | `PUT /api/v1/presence`: a visible tab's or a foreground app's heartbeat, one sorted-set member in Valkey per client (soloclef_notify/presence). While one is live the worker pushes nothing to that person's phone. |
| `internal/livechanges` | `GET /api/v1/events`: one Server-Sent Events stream per signed-in tab or app (session only), saying what kind of thing changed for the account and never its contents; the clients reload through the REST routes. Fed by the live-change bus (Valkey pub/sub, `soloclef_notify/livechange`), which the worker, the indexer and the API's background work publish on; `Writes` publishes after every successful write request from one table (`rules.go`, which `cmd/api` holds every served write route to). The hub fans out per account in memory, replays a reconnect from the same process (`Last-Event-ID`) or tells the client to reload, sends a heartbeat every 25 s and ends a stream after 10 minutes. |
| `internal/appfeedback` | Feedback from every one of the owner's apps: `POST /api/v1/feedback` (public; an app's own key from `SOLOCLEF_API_FEEDBACK_APP_KEYS_FILE`, or a Soloclef session as app "soloclef", the only rows with a user id), its CORS preflight for the origins in `SOLOCLEF_API_FEEDBACK_ORIGINS`, and the administrators' list. Budgets per client address and per app in the limiter's counter. Not mounted without the keys file. |
| `internal/installedbuilds` | Test support: the phone bundles already installed from the App Store (today one: iPhone 1.2.0, build 5), each as a snapshot of the `openapi.json` its client was typed from and the routes its source calls (`snapshots/`, taken by `takesnapshot/`), and the registry of compatibility answers kept only for them (`compat.go`, each marked `// installed-builds: <id>` in its code). `cmd/api`'s `installed_builds_*_test.go` hold the server to them: every call served, and every request sent through `serve()` against a real Postgres, answered without a 5xx and readable by the build. Its README says how to run it, take a snapshot when the app is released, and retire one. |
| `internal/appversions` | Which phone app versions are still in use (`push_devices.app_version`, the App Store's version), for `soloclef-api app-versions` and the retirement rule of `internal/installedbuilds`. |
| `internal/appupdates` | The phone app's own over-the-air update server (Expo Updates protocol v1): `GET /api/v1/app-updates/manifest` and `GET /api/v1/app-updates/assets/{hash}`, public (signed, asked before sign-in), and `soloclef-api app-updates publish/rollback/list/prune/delete` (`cmd/api/app_updates.go`). Manifests are signed at publish with a key the server never holds; updates, files and asked-about runtimes live in Postgres (migration 00038). `docs/app-updates.md`. |
| `cmd/api` | The process: config, pool, routes, shutdown (`serve` is the server on a listener, which the installed builds' contract test runs whole). |

## Commands

```bash
cd soloclef_api && go test ./...
cd soloclef_api && go vet ./... && gofmt -l .

# Every query is generated; change a .sql file and regenerate.
cd soloclef_api && sqlc generate
```

## Do not

- Do not remove a route, a response field or a query value an installed
  phone build uses without retiring its snapshot first
  (`internal/installedbuilds/README.md`). When the installed builds' tests
  fail, the fix is the server, a registered compatibility answer, or a
  retired snapshot; never an edited snapshot or a case that expects the
  breakage.
- Do not add a route without ordinary tests of what it does: the status, the
  body the web and phone apps read, and the rows it leaves.
- Do not commit a fixture with an account's own text in it. This repository has
  a public copy; replace the free text and say in the test that you did.
- Do not call a model provider directly. Every model call goes through the
  model proxy (LiteLLM); heavy work (parsing, indexing, Studio builds) is
  queued for the worker, not run in a request.
- Do not guess. Where the API cannot be sure — a credential nothing here can
  verify, a body it cannot read, a setting nobody gave — it refuses in so many
  words or fails loudly.
- Do not write a query by hand, and do not edit a `*.sql.go` file. A query goes
  in the slice's `queries.sql` and comes back through `sqlc generate`.
- Do not give a setting that names a server a default. An unconfigured
  container must refuse to start.
- Do not rename the session cookies (`soloclef_session`,
  `soloclef_refresh`), the `X-Soloclef-Client` header, the token audience,
  the API key prefix or the queue names casually. They are wire names that
  signed-in browsers, installed apps, running MCP servers and queued messages
  carry; renaming one signs people out, retires keys or strands work, and the
  proxy (`docker/proxy-go/routes.caddy`) matches the cookies by name.
- Do not render a number without deciding which renderer. A float is written
  differently by the shortest form and the `repr`-style form (`1e16` against
  `1e+16`, `0.00001` against `1e-05`), and a `json` column's *stored* text is
  a third form again. All three are in `internal/wirejson`; each answer
  keeps the one its clients read, and picking the wrong one differs by one
  byte per float, which no happy-path test catches.
- Do not write a 500 without deciding whether it keeps its CORS headers. A
  failure a route catches keeps them; an uncaught one calls
  `corsmirror.Suppress`, and a failure while *rendering* is uncaught because
  it happens after the route returned. Provoke one 500 per new route with an
  `Origin` and count the headers.
- Do not fire a write's side effect where you decide on it. Register it with
  `database.Effects` and let the commit run it; a transaction that rolls back
  owes nothing.
- Do not register an enqueue the route has to be able to *revert* with
  `database.Effects`. An effect cannot fail the request and some enqueues
  must: the document delete and the account delete put their marker back and
  answer 503. Those routes are two transactions with a compensation between
  them, not one with an effect after it.
- Do not write a task message by hand, and do not add a second encoder. One
  module writes them (`soloclef_celery`), the API and the worker both require
  it. A call site says which shape it is: `produce.Delay(task, args…)` for
  positional arguments, a `produce.Message` for keyword arguments or options.
- Do not leave the log context off a message. Every task published during a
  request carries `soloclef_log_context` (`internal/celeryqueue.LogContextFor`).
- Do not write a read without checking its `ORDER BY` for **ties**. A column
  that is not unique — `position`, `name`, `created_at` — leaves the order of
  the tied rows to the plan, and a prepared statement goes from a custom to a
  generic plan on its fifth execution on a connection. End the order on `id`,
  and ask for the same read ten times in a row before trusting its order.
  The same applies to an order no response carries, such as the events a
  bulk move publishes, one per row.
- Do not read a query parameter with `url.Values.Get`. A query string may name
  one twice, and the API reads the **last** value
  (`internal/requestnumber.QueryValue` is the one way to find a parameter's
  value).
- Do not publish a domain event because the route looks like it should. Which
  moves publish `document.entered_folder` is decided in one place
  (`internal/folders/arrival.go`): a move that changes nothing, a
  move out to the root, and a document whose status is not exactly `ready`
  each write the row and publish nothing. Register the publish with
  `database.Effects`.
- Do not refuse a number that is too wide for its column anywhere but where
  the statement that fails on it would run, so the 500 lands **after** every
  refusal the route decides before it. `internal/requestbody`'s
  `OptionalNumber` carries `OutOfRange` per field for exactly this reason.
- Do not loop over a query's rows writing one row per iteration unless the
  query says what order they come in: a bare `DISTINCT` or a missing
  `ORDER BY` leaves it to the plan, and the rows written are then numbered in
  a different order on different runs.
- Do not pass a `map[string]any` as a task's argument when its key order can
  be read: `soloclef_celery`'s encoder sorts a map's keys. `celery.Mapping` is
  the ordered form.
- Do not add a route with an unsafe method without checking what
  `internal/csrforigin` does with it.
- Do not read a setting without checking **which** boolean parser reads it.
  Most switches are exactly `true` or `false`; `DISABLE_NEW_AGENT_STACK` is
  the loose one (`1`, `true`, `yes` or `on`). `internal/config` carries both.
- Do not trim a string with `strings.TrimSpace` where it is stripped before
  it is stored: `internal/trimspace` is the one definition, which also
  strips U+001C–U+001F.
- Do not multiply two numbers from a request and hand the product to a
  query in an int64. It wraps silently and answers 200 about a **different**
  page; compute it at full width and let the statement refuse it
  (`internal/documents/paging.go`).
- Do not re-validate on the way out what the write path validated on the way
  in: a stored address re-parsed on every read could only turn one row into a
  500 for its own owner.
