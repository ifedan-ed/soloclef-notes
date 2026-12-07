# Optional features

Everything on this page is off in the example settings. Each feature is
switched on in `docker/.env.go`, and some also need a secret file. The
commands use the `dc` function from [Install](self-hosting.md#3-start-it).

## Adding a secret file

Optional secrets are not part of the main Compose file, because a file that
is listed there must exist on every server. You add them in a Compose
override file of your own, for example `docker/compose.local.yml`:

```yaml
services:
  api:
    secrets: [oidc_client_secret, smtp_password]
secrets:
  oidc_client_secret:
    file: ./secrets-go/oidc_client_secret
  smtp_password:
    file: ./secrets-go/smtp_password
```

Paths are relative to `docker/`. Each file goes in your secrets directory with
mode 0444, like the others. Inside the container the file appears as
`/run/secrets/<name>`, and that is the path you give the setting.

Add the override to the `dc` function, after the main file, and use it for
every command from then on:

```bash
dc() { docker compose -p soloclefgo --env-file docker/.env.go -f docker/docker-compose.go.yml -f docker/valkey-password.yml -f docker/compose.local.yml "$@"; }
```

Each section below says which service needs which file.

## Single sign-on

People can sign in through any OpenID Connect provider, such as Pocket ID,
Authentik or Keycloak. The password form stays beside it.

1. In the provider, create a client for Soloclef with the redirect URL
   `https://notes.example.org/auth/oidc/callback`.
2. Save its client secret as `oidc_client_secret` and give it to the `api`
   service, as shown above.
3. Set these in `docker/.env.go`:

    ```dotenv
    SOLOCLEF_API_OIDC_ENABLED=true
    SOLOCLEF_API_OIDC_ISSUER=https://id.example.org
    SOLOCLEF_API_OIDC_CLIENT_ID=<client id>
    SOLOCLEF_API_OIDC_CLIENT_SECRET_FILE=/run/secrets/oidc_client_secret
    SOLOCLEF_API_OIDC_REDIRECT_URL=https://notes.example.org/auth/oidc/callback
    SOLOCLEF_API_OIDC_PROVIDER_NAME=example-sso
    SOLOCLEF_API_OIDC_DISPLAY_NAME=Example SSO
    SOLOCLEF_WEB_SSO_BUTTON_LABEL=Continue with Example SSO
    SOLOCLEF_API_OIDC_APP_REDIRECTS=soloclef://auth
    ```

    The issuer must match the provider's discovery document exactly. The
    provider name is what each person's sign-in link is stored under: pick
    one and never change it, or everyone's link is lost. The display name
    is how messages refer to the provider. The button label
    may be left empty for "Continue with single sign-on". Leave the app
    redirects empty to keep single sign-on to the website only.

4. Rebuild and restart: `dc up -d --build`.

Single sign-on signs a person in to the account with the same email address,
if that address is confirmed. Whether it makes accounts for new addresses
follows `SOLOCLEF_API_SIGNUP_ALLOWED` (see
[Who can join](self-hosting.md#who-can-join)). Who may use the client at all
is decided in your provider.

## Email

The server sends password-reset links and, when people ask for it,
automation results. Without email, people cannot reset a forgotten password
themselves: Forgot password? says that password reset by email isn't
available on this server, and you set it with `set-password`. People who
know their password can still change it under Settings, Security.

```dotenv
SOLOCLEF_API_SMTP_ENABLED=true
SOLOCLEF_API_SMTP_HOST=smtp.example.org
SOLOCLEF_API_SMTP_PORT=587
SOLOCLEF_API_SMTP_SECURITY=starttls
SOLOCLEF_API_SMTP_USERNAME=notes@example.org
SOLOCLEF_API_SMTP_PASSWORD_FILE=/run/secrets/smtp_password
SOLOCLEF_API_SMTP_FROM=Soloclef <notes@example.org>
SOLOCLEF_API_SMTP_TIMEOUT_SECONDS=20
```

The security mode is `starttls`, `tls` or `none`. It is never guessed from
the port. Give the password to the `api` service as `smtp_password`. For a
relay that needs no sign-in, leave the username and the password file both
empty.

This is the server's own mail. The mailboxes people connect for the
assistant to read are separate, and are set up by each person under
Settings, Connectors.

## Hearth (WebDAV) connection

People can pick files from one Hearth server, or any server that speaks
Nextcloud's protocols (Nextcloud itself included); the apps call it the
Hearth (WebDAV) connection. Name it and say how many
files are fetched at once:

```dotenv
SOLOCLEF_API_NEXTCLOUD_BASE_URL=https://cloud.example.org
SOLOCLEF_API_NEXTCLOUD_DOWNLOAD_CONCURRENCY=4
```

Nothing is needed on that server. Each person connects with its own
sign-in (Nextcloud's Login Flow v2, which Hearth also offers), which gives Soloclef an app password for their account. The
same app password reaches their contacts and calendars (CardDAV and CalDAV,
under remote.php/dav) and, where the Notes app is installed, their notes;
nothing more is set up for those. A server without the Notes app is told so
in the chat when someone asks about notes.

## Exa, Tavily and Browserbase keys

Exa and Tavily (web search) and Browserbase (a cloud browser) are built in.
The server may provide a key for each, and every person can add their own
under Settings, Connectors, where it is checked with the provider and
stored encrypted. Each person chooses, per service, which key their account
uses: This server's key (offered only when the server has one) or My own
key. Someone with no key of their own uses the server's; adding a key
selects it. The server's key is never shown.

A call uses the chosen key and nothing else. If someone's own key is
refused, the call fails and says so; it is not tried again on the server's
key, nor the other way round.

To provide a server key, put it in a secret file mounted for the `api`
service (and for `worker` too for Exa and Tavily, which automations search
with; see Adding a secret file) and set:

```dotenv
SOLOCLEF_API_EXA_API_KEY_FILE=/run/secrets/exa_api_key
SOLOCLEF_API_TAVILY_API_KEY_FILE=
SOLOCLEF_API_BROWSERBASE_API_KEY_FILE=/run/secrets/browserbase_api_key
SOLOCLEF_API_BROWSERBASE_PROJECT_ID=<project id>
```

An empty line means the server has no key for that service. Browserbase's
key file and project id are set together or not at all.

### Browserbase

The chat reads web pages by fetching them, which runs no JavaScript, so a page
drawn by script reads as empty. With Browserbase, the chat has a second
tool, Open pages in a browser, which opens such a page in Browserbase's cloud
browser and reads what it shows, for anyone with a Browserbase key to use. The research box's Read page uses it too for
a page the fetch found drawn by script. Sessions are opened with recording and
logging off and released as soon as the pages are read.

A Browserbase account has an API key (Settings, API keys) and the id of the
project sessions are opened in; a person adding their own enters both in
the Browserbase dialog, and they are checked with Browserbase before they
are saved. The addresses the model asks for are held to the page reader's rule: a
private, local or cloud-metadata address is refused before a browser is
opened, and so is a page that ends up at one.

## Google Drive

People can pick files from their Drive with Google's own picker. Soloclef
only ever sees the files they pick.

In the Google Cloud console:

1. Create a project, or use one you have.
2. Enable the Google Drive API and the Google Picker API.
3. Set up the OAuth consent screen. Add the scope `.../auth/drive.file`,
   and nothing broader.
4. Create an OAuth client of type Web application, with the redirect URI
   `https://notes.example.org/api/v1/auth/google/drive/connector/callback`.
5. Create an API key, restricted to the Google Picker API and to your site's
   address.

Save the client secret as `google_oauth_client_secret`. Both the `api` and
the `worker` service need it, because the worker keeps picked files in step
with Drive:

```yaml
services:
  api:
    secrets: [google_oauth_client_secret]
  worker:
    secrets: [google_oauth_client_secret]
secrets:
  google_oauth_client_secret:
    file: ./secrets-go/google_oauth_client_secret
```

Then set:

```dotenv
SOLOCLEF_GO_GOOGLE_OAUTH_CLIENT_ID=<client id>.apps.googleusercontent.com
SOLOCLEF_GO_GOOGLE_OAUTH_CLIENT_SECRET_FILE=/run/secrets/google_oauth_client_secret
SOLOCLEF_API_GOOGLE_DRIVE_REDIRECT_URI=https://notes.example.org/api/v1/auth/google/drive/connector/callback
SOLOCLEF_API_GOOGLE_PICKER_API_KEY=<the API key>
SOLOCLEF_API_GOOGLE_PICKER_APP_ID=
SOLOCLEF_WORKER_GOOGLE_DRIVE_ENABLED=true
SOLOCLEF_WORKER_GOOGLE_DRIVE_CONCURRENCY=4
```

The app ID is the project number. Leave it empty when it is the number the
client ID starts with.

## Microsoft mailboxes

Microsoft no longer lets IMAP sign in with a password, so Outlook.com and
Microsoft 365 mailboxes connect through Microsoft's sign-in. Without this,
people can still connect any mailbox that takes an app password.

In the Microsoft Entra admin center, register an application:

1. Choose who may sign in: personal accounts, work and school accounts, or
   both.
2. Add a Web redirect URI:
   `https://notes.example.org/api/v1/auth/microsoft/mail/connector/callback`.
3. Under API permissions, add the delegated permissions `openid`, `email`,
   `profile`, `offline_access` and `IMAP.AccessAsUser.All`.
4. Create a client secret.

Save the secret as `microsoft_mail_client_secret` and give it to both `api`
and `worker`, as for Google Drive above. The worker needs it because
automations read mail too. Then set:

```dotenv
SOLOCLEF_API_MICROSOFT_MAIL_CLIENT_ID=<application id>
SOLOCLEF_API_MICROSOFT_MAIL_CLIENT_SECRET_FILE=/run/secrets/microsoft_mail_client_secret
SOLOCLEF_API_MICROSOFT_MAIL_TENANT=common
SOLOCLEF_API_MICROSOFT_MAIL_REDIRECT_URI=https://notes.example.org/api/v1/auth/microsoft/mail/connector/callback
```

The tenant is `common` for personal and work accounts, `organizations` for
work and school accounts only, `consumers` for personal accounts only, or
your own tenant's id or domain.

## MCP servers that sign in with OAuth

People can add MCP servers that need no sign-in, an API key or a bearer token
without any server setting. For servers that sign in with OAuth, set the
callback:

```dotenv
SOLOCLEF_API_MCP_OAUTH_REDIRECT_URI=https://notes.example.org/api/v1/connectors/mcp/oauth/callback
```

## Phone pushes

The worker can push a notification to people's phones when a Studio output
is ready or fails, a source fails, an automation run ends or a mail draft is
waiting. Every notification also stays in the inbox, pushed or not.

```dotenv
SOLOCLEF_WORKER_PUSH_ENABLED=true
```

Android phones are pushed straight to Google's Firebase Cloud Messaging
(FCM). Google only delivers a push to the app built with that Firebase
project, so as with Apple below, a server you run reaches only a copy of the
app you build and publish yourself. Give the worker your Firebase project's
service account key (Firebase console, Project settings, Service accounts,
Generate new private key):

```dotenv
SOLOCLEF_GO_FCM_SERVICE_ACCOUNT_SOURCE=/srv/keys/firebase-service-account.json
SOLOCLEF_WORKER_FCM_SERVICE_ACCOUNT_FILE=/run/secrets/fcm_service_account
```

Without one, leave the source as `/dev/null` and the file empty; Android
users still see everything in the app's inbox.

iPhones are pushed straight to Apple. Apple only accepts a push signed with
a key from the developer team that publishes the app. For the App Store app
that is the publisher's key, so a server you run cannot push to it. If you
build and publish your own copy of the app, set your team's key:

```dotenv
SOLOCLEF_GO_APNS_KEY_SOURCE=/srv/keys/AuthKey_ABC123.p8
SOLOCLEF_WORKER_APNS_KEY_FILE=/run/secrets/apns_key
SOLOCLEF_WORKER_APNS_KEY_ID=ABC123
SOLOCLEF_WORKER_APNS_TEAM_ID=<team id>
SOLOCLEF_WORKER_APNS_TOPIC=<your app's bundle id>
SOLOCLEF_WORKER_APNS_ENVIRONMENT=production
```

Set all of these or none. With none, leave the key source as `/dev/null`;
iPhone users still see everything in the app's inbox. The environment is
`production` for App Store and TestFlight builds and `sandbox` for
development builds.

## Studio sandboxes

Reports, spreadsheets and interactive pages are built in sandboxes, and a
slide deck uses one to draw its preview. Without sandboxes, asking for one of
those says it isn't available on this server. Audio and video overviews, mind
maps, flashcards, quizzes and infographics do not need them, and neither does
Download as PDF under a chat answer: the API typesets the answer itself, with
the Typst program and fonts in its image.

Each sandbox is a container with no network, started from an image the stack
builds. The `sandboxd` service starts them, and for that it holds the host's
Docker socket. Anything that can use that socket can act as root on the
host, so `sandboxd` is kept on a network that only the API and the worker can
reach, and every request to it needs a key. Switch sandboxes on only on a
host where that is acceptable.

Make the key:

```bash
openssl rand -hex 32 > docker/secrets-go/sandbox_api_key
chmod 0444 docker/secrets-go/sandbox_api_key
```

For reports, decks, tables and pages:

```dotenv
SOLOCLEF_API_SANDBOX_ENABLED=true
SOLOCLEF_API_SANDBOX_CPU=2
SOLOCLEF_API_SANDBOX_MEMORY=4Gi
SOLOCLEF_API_SANDBOX_IDLE_TTL_SECONDS=600
SOLOCLEF_API_SANDBOX_COMMAND_TIMEOUT_SECONDS=300
SOLOCLEF_API_SANDBOX_MAX_PER_ACCOUNT=3
```

Then `dc up -d --build`. Leave `COMPOSE_PROFILES=sandbox-true` as it is: it
lets the sandbox service start when the switch is on. The sandbox image is
about 2 GB on disk.

### What a sandbox contains

The image (`docker/sandbox`) is Debian 13 with only what the documents and a
model's code use:

- Python 3.13 with matplotlib, NumPy, pandas, openpyxl, XlsxWriter,
  python-docx, pypdf, ReportLab and WeasyPrint. Versions are pinned in
  `docker/sandbox/requirements.txt`. There is no pip: a sandbox has no network.
- LibreOffice (Writer, Calc, Impress and Math, headless), which converts and
  checks documents, recalculates workbooks and draws a deck's preview.
- poppler-utils (`pdfinfo`, `pdftotext`, `pdffonts`), which measure every
  rendered document.
- Fonts: Carlito and Caladea (metric twins of Calibri and Cambria, which decks
  are drawn in), DejaVu, Liberation and Noto CJK.
- The document instructions the model reads, in `/opt/skills`.

Every sandbox runs with no network, a read-only root, its own CPU and memory
limit and no capabilities. Commands run as uid 1000 (`sandbox`), and only
`/workspace`, `/tmp` and `/home/sandbox` can be written, all held in the
sandbox's memory.

After changing the image, check it with the opt-in tests, each pointed at the
new tag: `SOLOCLEF_TEST_SANDBOX_IMAGE` (with `SOLOCLEF_TEST_DOCKER_SOCKET`) in
`soloclef_sandboxd`, and `SOLOCLEF_TEST_SANDBOX_URL` with
`SOLOCLEF_TEST_SANDBOX_KEY` against a running `sandboxd` in
`soloclef_assistant/deliverables`.

`SOLOCLEF_API_SANDBOX_MAX_PER_ACCOUNT` is how many sandboxes one person may
hold at once. A Studio output or an automation that finds all of them in use
waits for one, up to ten minutes, and shows "Waiting for a sandbox" meanwhile;
a chat is told straight away. At most 32 requests of one person wait at once;
past that, a new one is told straight away, as a chat is. Studio outputs give their sandbox back as soon
as they finish, and an unused one is removed after
`SOLOCLEF_API_SANDBOX_IDLE_TTL_SECONDS`.

`sandboxd` also keeps one spare sandbox started and unused, with the CPU and
memory above, so a new chat or output does not wait for a container to be
made. When one takes it, the next spare is started. The spare has the same
confinement as every sandbox, belongs to nobody until it is taken and counts
against no one's limit. It also keeps the sandbox image in use, so a clean-up
of unused Docker images does not remove it. Which person each taken spare
belongs to is kept in the `sandbox_claims` volume, so a restart of `sandboxd`
keeps everyone's sandboxes.

## Video overviews

A video overview is a narrated slide deck. The worker draws each slide and
its animations itself and joins them with the narration, so it needs no
sandbox, only your speech model.

```dotenv
SOLOCLEF_WORKER_VIDEO_ENABLED=true
SOLOCLEF_WORKER_VIDEO_RESVG=/usr/local/bin/resvg
SOLOCLEF_WORKER_VIDEO_FRAME_WORKERS=4
SOLOCLEF_WORKER_VIDEO_RENDER_TIMEOUT=15m
SOLOCLEF_WORKER_VIDEO_MAX_RENDERS=1
SOLOCLEF_WORKER_VIDEO_NARRATION_VOICE=kokoro:af_heart
SOLOCLEF_WORKER_VIDEO_NARRATION_INSTRUCTIONS=
```

The narration voice must be one of your speech model's voices.

Each slide is narrated part by part: one passage as the slide appears, then
one for each bullet, column, row, event, figure or stage as it comes in.
Every passage is a speech request of its own, so a part comes in as its
passage starts. A 20-slide video with four passages a slide makes 80 speech
requests; `SOLOCLEF_WORKER_TTS_CONCURRENCY` sets how many run at once, and
`SOLOCLEF_WORKER_TTS_MAX_ATTEMPTS` how many times a failed one is tried.

## Hosted parsers

Uploads are read on the server by default. You can also offer Datalab,
LlamaParse or Unstructured, which read scans, tables and figures more
closely. A file someone sends to one of them leaves your server, and the
service bills you for it.

Each parser is offered once its key is set. Put the keys and their settings
in `docker/.env.go`:

```dotenv
DATALAB_API_KEY=<key>
DATALAB_MODE=balanced

LLAMA_CLOUD_API_KEY=<key>
LLAMA_CLOUD_BASE_URL=<LlamaParse's API address for your key's region>
LLAMA_PARSE_TIER=cost_effective
LLAMA_PARSE_VERSION=latest

UNSTRUCTURED_API_KEY=<key>
UNSTRUCTURED_API_URL=<your account's API endpoint>
UNSTRUCTURED_STRATEGY=hi_res
```

Then pass them to the `api`, `indexer` and `worker` services in your override
file. These three must always get the same parser settings:

```yaml
x-hosted-parsers: &hosted-parsers
  DATALAB_API_KEY: ${DATALAB_API_KEY}
  DATALAB_MODE: ${DATALAB_MODE}

services:
  api:
    environment: *hosted-parsers
  indexer:
    environment: *hosted-parsers
  worker:
    environment: *hosted-parsers
```

Add only the parsers you use. Once a key is set, its other settings are
required:

| Parser | Settings |
| --- | --- |
| Datalab | `DATALAB_MODE`: `lite`, `fast`, `balanced` or `accurate`. |
| LlamaParse | `LLAMA_CLOUD_BASE_URL`: LlamaParse's US or EU API address, whichever your key belongs to. `LLAMA_PARSE_TIER`: `fast`, `cost_effective`, `agentic` or `agentic_plus`. `LLAMA_PARSE_VERSION`: `latest` or a dated version. |
| Unstructured | `UNSTRUCTURED_API_URL`: your account's endpoint. `UNSTRUCTURED_STRATEGY`: `auto`, `fast`, `hi_res`, `ocr_only` or `vlm`. |

`SOLOCLEF_PARSER_DEFAULT` stays `local` unless you want uploads to use a
hosted parser when nobody chooses one.

## Error reports

The website's errors, the phone app's and the server's own (the API, the
worker and the indexer) can go to a Sentry-compatible collector such as GlitchTip or Sentry. Make
three projects there, one each for the website, the app and the server, and
put each project's DSN in a file of its own in your secrets directory:

```bash
cd docker/secrets-go
printf '%s\n' "<the website project's DSN>" > error_reports_web_dsn
printf '%s\n' "<the app project's DSN>" > error_reports_app_dsn
printf '%s\n' "<the server project's DSN>" > error_reports_server_dsn
chmod 0444 error_reports_*_dsn && cd ../..
```

Add them in your override ([Adding a secret file](#adding-a-secret-file)):

```yaml
services:
  api:
    secrets: [error_reports_web_dsn, error_reports_app_dsn, error_reports_server_dsn]
  worker:
    secrets: [error_reports_server_dsn]
  indexer:
    secrets: [error_reports_server_dsn]
secrets:
  error_reports_web_dsn:
    file: ./secrets-go/error_reports_web_dsn
  error_reports_app_dsn:
    file: ./secrets-go/error_reports_app_dsn
  error_reports_server_dsn:
    file: ./secrets-go/error_reports_server_dsn
```

Then switch them on:

```dotenv
SOLOCLEF_API_ERROR_REPORTS_ENABLED=true
SOLOCLEF_API_ERROR_REPORTS_ENVIRONMENT=production
SOLOCLEF_API_ERROR_REPORTS_WEB_DSN_FILE=/run/secrets/error_reports_web_dsn
SOLOCLEF_API_ERROR_REPORTS_APP_DSN_FILE=/run/secrets/error_reports_app_dsn
SOLOCLEF_API_ERROR_REPORTS_SERVER_DSN_FILE=/run/secrets/error_reports_server_dsn
```

The website and the app never hold a DSN: the code is public, so a key in it
would be too. They send their reports to the API (`POST /api/v1/errors/web`
and `/api/v1/errors/app`), which forwards them with the DSN. They send
nothing until `GET /api/v1/errors` says their reports are taken.

What the API takes:

- From the website, only reports whose `Origin` is the site's own
  (`SOLOCLEF_API_FRONTEND_URL`). From the app, only reports with the header
  `X-Soloclef-Client: app`.
- At most 200 KB a report, 20 reports from one address (an IPv6 /64 counts
  as one) in 10 minutes, and 300 an hour from everyone, for the website and
  the app each. Reports over that are dropped.
- Only error events. Before a report leaves, the API removes the person, the
  request's headers except the User-Agent, cookies, query strings, email
  addresses and tokens. The collector sees the server's address, never the
  visitor's.

A report holds the error's type, its stack, the page or screen it happened
on, the browser or phone system and the version. The app never sends an
error's message; the website sends one only for errors the browser writes
about the code (`TypeError` and the like). The server's own reports are every
line the API, the worker and the indexer log as an error, a request's crash
included.

GlitchTip neither enforces a key's rate limit nor checks where a report
comes from. If your collector is reachable from the internet, have its front
proxy refuse report posts to these three projects from anywhere but your
server.

## Models on your own network

People's own model connections may not reach addresses inside your network
unless you allow them. To let them use, say, an Ollama machine at
`192.168.1.20`, add it to the site's list of allowed hosts:

```bash
dc exec -T postgres sh -c 'psql -U "$POSTGRES_USER" "$POSTGRES_DB"' <<'SQL'
INSERT INTO site_settings (key, value)
VALUES ('model_connection_allowed_hosts', '["192.168.1.20"]')
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now();
SQL
```

The value is a JSON list of host names or addresses.
