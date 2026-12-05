# Quick start

This runs Soloclef from ready-made images, with nothing to build. It takes a
few minutes on a fresh server. The [Install](self-hosting.md) page covers the
same stack built from source, with every option.

## What you need

- A Linux host with Docker Engine 24 or later and Compose 2.24 or later
  (`docker compose version`). Docker's own guide installs both:
  [Install Docker Engine](https://docs.docker.com/engine/install/).
- git, to fetch the files (`apt install git` on Debian and Ubuntu).
- 2 CPUs, 8 GB of memory and 10 GB of free disk.
- An API key from a model provider. The quick start uses
  [OpenRouter](https://openrouter.ai/keys), which serves every model Soloclef
  needs with one key. Any other provider works; see
  [Use another provider](#use-another-provider).

## Start it

```bash
git clone https://github.com/ifedan-ed/soloclef-notes soloclef
cd soloclef/docker/quickstart
cp .env.example .env
```

Open `.env` and change the first section: your site's https address (four
lines), `MODEL_PROVIDER_API_KEY` and, if you like, the brand name. Then make
the secrets and start:

```bash
./init-secrets.sh
docker compose up -d
```

The first start pulls the images and prepares the database, which takes a
minute or two. `docker compose ps` shows each service as healthy when it is
ready, and `docker compose logs -f api` shows the API's log.

`init-secrets.sh` writes random passwords and keys into `secrets/`, among
them `valkey_password`, the password of Valkey, the job queue. Keep a copy of
that directory: `session_secret` encrypts what people store in their
connections, and without it those cannot be opened again. Running the script
again never replaces a file that is already there.

## Make your account

Sign-ups are off, so make your own account from the command line. The
password is read from standard input, so it stays out of your shell history:

```bash
printf '%s\n' "your password" | docker compose exec -T api soloclef-api set-password you@example.com
docker compose exec api soloclef-api set-admin you@example.com true
```

Add other people the same way.

## Put https in front

The site listens on `127.0.0.1:8080` over plain http. Put a TLS proxy in
front of it. With Caddy on the same host:

```text
notes.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

The [Install](self-hosting.md#4-put-https-in-front) page has an nginx example
and what any proxy must allow (streaming, long requests, large uploads).

### Trying it on your own computer

Without a domain or https, set these in `.env` and open
http://localhost:8080:

```dotenv
SOLOCLEF_API_PUBLIC_URL=http://localhost:8080
SOLOCLEF_API_FRONTEND_URL=http://localhost:8080
SOLOCLEF_API_ALLOWED_ORIGINS=http://localhost:8080
SOLOCLEF_API_ERROR_REPORT_URL=http://localhost:8080/contact
SOLOCLEF_API_SESSION_COOKIE_SECURE_POLICY=auto
```

Then `docker compose up -d` again. The phone app needs https, so it cannot
connect to this.

## Update

```bash
docker compose pull
docker compose up -d
```

When you also update the files with `git pull`, run `./init-secrets.sh`
after it. It adds any secret file a newer version needs and keeps the ones
you have. An install made before Valkey had a password gets
`valkey_password` this way, and the next `docker compose up -d` restarts
Valkey with it.

The database schema is brought up to date before the other services start.
`SOLOCLEF_IMAGE_TAG` in `.env` chooses the build: `latest` follows the main
branch, and a release number such as `1.4.0` stays on that release until you
change it. All images always run the same tag.

Back up the `secrets/` directory and the Docker volumes; see
[Updating and backups](operations.md).

## Use another provider

`litellm.yaml` lists the four models Soloclef asks for and where each one is
sent:

| Name in Soloclef | What it is for | Quick start sends it to |
| --- | --- | --- |
| `chat-model` | Chat answers, Studio outputs, automations | OpenRouter `openai/gpt-oss-120b` |
| `quick-model` | Short jobs such as naming a notebook | OpenRouter `openai/gpt-oss-20b` |
| `cloudflare-bge-m3` | Embeddings for search (BGE-M3, 1024 numbers) | OpenRouter `baai/bge-m3` |
| `speech-model` | Audio and video overviews | OpenRouter `hexgrad/kokoro-82m` |

Change the `model` lines (and `api_base` where there is one) to any provider
[LiteLLM supports](https://docs.litellm.ai/docs/providers), then
`docker compose restart litellm`. The embedding model must stay BGE-M3 under
the name `cloudflare-bge-m3`: the indexer asks for that name, and documents
indexed with one embedding model cannot be searched with another.

People can also add their own model keys in the app
([Models](guide/models.md)).

## What the ready-made images leave out

The web app's pages are built ahead of time, and the published web image is
built without any one server's settings. It always shows Request access
instead of Create an account, has no single sign-on button and no absolute
links in its sitemap. To open sign-ups or offer single sign-on, build the
site from source as the [Install](self-hosting.md) page does.

Everything else is read when a service starts, so the
[optional features](optional-features.md) work here too: set them in `.env`,
put any key files in `secrets/`, and run `docker compose up -d`. For Studio
sandboxes, set `SOLOCLEF_API_SANDBOX_ENABLED=true` and the sandbox settings;
the next `docker compose up -d` pulls the sandbox image.

## The images

Every image is built for amd64 and arm64 from this repository by GitHub
Actions (`.github/workflows/images.yml`) and published as
`ghcr.io/ifedan-ed/soloclef-<name>`:

| Image | Service |
| --- | --- |
| `soloclef-api` | The API, with the chat in it |
| `soloclef-worker` | Studio outputs, audio and video, automations |
| `soloclef-indexer` | Makes uploaded documents searchable |
| `soloclef-parse-service` | Turns PDFs and office files into text |
| `soloclef-migrate` | Brings the database schema up to date at each start |
| `soloclef-mcp` | The MCP server for agents |
| `soloclef-web` | The web app, served by Caddy |
| `soloclef-sandboxd`, `soloclef-sandbox` | Studio sandboxes |

Tags: `latest` (main branch), the short commit hash of every build, and
`1.4.0` and `1.4` for a `v1.4.0` release.
