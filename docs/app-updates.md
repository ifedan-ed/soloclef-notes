# Phone app updates

The Soloclef API serves the phone app's over-the-air updates itself. A
phone app build asks the server it was built for for new JavaScript each
time it starts, and runs it from its next start. No third-party update
service is involved, and nothing is sent to one.

The server speaks the [Expo Updates protocol, version
1](https://docs.expo.dev/technical-specs/expo-updates-1/):

| Route | What it answers |
| --- | --- |
| `GET /api/v1/app-updates/manifest` | The newest update published for the phone's platform, runtime and channel (the `expo-platform`, `expo-runtime-version` and `expo-channel-name` headers), or `204` when there is nothing newer |
| `GET /api/v1/app-updates/assets/{hash}` | One file of an update, compressed with Brotli or gzip when the phone accepts it |

Both answer without a sign-in: an app asks before anyone signs in. Every
update is signed, and the app runs only an update whose signature checks
against the certificate built into it, so nothing between the server and
the phone can change an update unnoticed.

## Signing

Each update is signed with RSA-SHA256 when it is published, by the publish
command below. The private key stays with whoever publishes: the server,
its database and its backups never hold it. The app carries the matching
certificate (`codeSigningCertificate` in its app config) and the key id
`main`.

Keep the private key safe and backed up. Without it, no update can reach
the builds that carry its certificate; only a new store build with a new
certificate can.

## Publishing

Updates, their files and the runtimes installed builds ask for are kept in
Postgres (migration 00038), so they are in the database backup.
`soloclef-api app-updates` manages them:

```bash
dc run --rm --no-deps -T --user 0:0 \
  -v "$PWD/dist/ios:/run/ota/export:ro" \
  -v /path/to/private-key.pem:/run/ota/key.pem:ro \
  -v /path/to/certificate.pem:/run/ota/cert.pem:ro \
  api app-updates publish -dir /run/ota/export -config /run/ota/export/app-config.json \
    -platform ios -channel production -runtime RUNTIME -keyid main \
    -key /run/ota/key.pem -certificate /run/ota/cert.pem -message "what changed"
```

| Command | What it does |
| --- | --- |
| `app-updates publish` | Signs and stores an update made with `npx expo export --platform ios\|android`. The export folder holds the app config too (`npx expo config --type public --json`), whose `updates.url` must be this server's `SOLOCLEF_API_PUBLIC_URL` followed by `/api/v1/app-updates/manifest`. The key must belong to the certificate. `-dry` checks everything and stores nothing |
| `app-updates rollback` | Sends phones on a runtime back to the JavaScript built into the app, at their next start. Publishing again replaces it |
| `app-updates list` | Every channel, platform and runtime: the current update and when installed builds last asked |
| `app-updates prune -keep N` | Keeps the newest N updates of each runtime and removes the rest, with the files no remaining update uses |
| `app-updates delete -id ID` | Removes one update; the one before it becomes current again |

A publish is refused for a runtime no installed build has asked about,
because no phone would ever get it. Pass `-unseen-ok` for builds that are
not installed yet.

The phone app's `scripts/publish-update.sh` runs all of this for you: it
computes the runtime, exports the app and publishes it through the running
stack.

## Older builds

Builds of the phone app up to 1.2.1 ask Expo's update service, not this
server, and keep doing so until they are replaced by a newer version from
the store.
