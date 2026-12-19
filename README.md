# Datastore Console

A web console for browsing, editing, and deleting data in a local Firestore emulator running in Datastore mode. The console has no authentication. Use it in a trusted local development environment and keep its HTTP port off public networks.

## Run with Docker Compose

Install Docker with Compose and Linux container support on Windows, macOS, or Linux. Download [compose.yaml](compose.yaml) into a dedicated directory and run the following command there. Docker selects the console image for your CPU (amd64 or arm64). The Google emulator image has its own platform requirements. No Go, Node.js, make, or GHCR login is required.

```sh
docker compose up -d
```

Open <http://127.0.0.1:8080> or <http://localhost:8080>. If the emulator is still starting or restoring data, wait for it to start and use **Refresh** in the console.

To update the published images, run these commands in the same directory:

```sh
docker compose pull
docker compose up -d
```

To pin a published version, create a plain text file named `.env` next to `compose.yaml` with the following line (replace the example with an available tag), then run the same two commands. Remove the line to follow `latest` again.

```dotenv
CONSOLE_IMAGE=ghcr.io/taknb2nch/datastore-console:v0.4.2
```

Compose uses these defaults for unset variables. Empty values use the defaults for all settings except `DATASTORE_PERSISTENCE`. To customize them, copy [`.env.example`](.env.example) to `.env` and edit the values. Variables exported in your shell take precedence over `.env`.

| Environment variable | Default | Description |
| --- | --- | --- |
| `CONSOLE_IMAGE` | `ghcr.io/taknb2nch/datastore-console:latest` | Console image and tag. |
| `DATASTORE_PROJECT_ID` | `datastore-console-local` | Project ID shared by the emulator, console, and host applications. Use lowercase letters, digits, and hyphens, starting with a letter or digit. |
| `DATASTORE_DATA_DIR` | `./data` | Host directory for emulator data. Relative paths are resolved from the Compose file's directory. |
| `DATASTORE_PERSISTENCE` | `true` | Enables persistence with `true` or runs in memory with `false`. The emulator rejects other values, including an empty value. |
| `FIRESTORE_PORT` | `8081` | Host port for the emulator on `127.0.0.1`. |
| `CONSOLE_PORT` | `8080` | Host port for the console on `127.0.0.1`. |

Stop the services with `docker compose down` and wait for it to finish. To switch projects, stop the current services before changing `DATASTORE_PROJECT_ID` in `.env`, then run `docker compose up -d`. Each project has its own data. To change the ports, follow the same stop, edit, and start sequence using `FIRESTORE_PORT` and `CONSOLE_PORT`. For example, with `CONSOLE_PORT=8092`, open <http://localhost:8092> or <http://127.0.0.1:8092>.

### Connect a host application

Set your Datastore client to use the published emulator address and the same project ID configured in Compose. With the defaults, run the application with these settings.

```sh
DATASTORE_EMULATOR_HOST=127.0.0.1:8081 \
DATASTORE_PROJECT_ID=datastore-console-local \
./your-application
```

If you changed the published emulator port, use `127.0.0.1:<FIRESTORE_PORT>`. The console connects over the Compose network at `firestore:8081`.

### Emulator data

With persistence enabled, the emulator writes its export to `<DATASTORE_DATA_DIR>/<DATASTORE_PROJECT_ID>/datastore-emulator-export/` on a graceful stop. The next start imports that export if present. A project without an export starts empty. Both `.env` and the export directory are ignored by Git.

To switch to in-memory operation, run `docker compose down`, set `DATASTORE_PERSISTENCE=false` in `.env`, then run `docker compose up -d`. Each start in this mode begins with an empty emulator and changes are discarded on stop. Saved exports are left untouched. Stop the services, set `DATASTORE_PERSISTENCE=true`, and start them again to restore the previous export for the configured project and data directory.

During operation the emulator holds changes in memory. A forced kill, host crash, or shutdown that exceeds the two-minute grace period can lose changes since the last successful export. The emulator writes to a separate directory and switches the active export only after the write completes. If startup fails to import an export, recover it from a known good copy or move the export directory aside to start empty. On Linux, these files may be owned by root. Use one emulator at a time for a given project and data directory. Back up the export after a successful stop when you need to keep a copy.

## Run only the console image

To use only the console image with an existing emulator, use the public image. Set the endpoint and project ID to match that emulator. For example, if the emulator is reachable from the container at `host.docker.internal:8081`:

```sh
docker run --rm --add-host=host.docker.internal:host-gateway \
  -p 127.0.0.1:8080:8080 \
  -e DATASTORE_EMULATOR_HOST=host.docker.internal:8081 \
  -e DATASTORE_PROJECT_ID=your-local-project \
  ghcr.io/taknb2nch/datastore-console:latest
```

The emulator must listen on an address reachable from the Docker network. For an emulator on a shared Docker network, use its service name and join that network with `--network`. Mounting existing data is unnecessary. The console image builds the UI internally and runs as a non-root user with only the application binary.

## Run the binary directly

To build from source, install Go 1.27 or later and Node.js 22.18.0 or later. Use Node.js 22.18+ on the 22.x line, or a Vite-supported newer release such as Node.js 24.

```sh
npm --prefix frontend ci
make build
```

The build writes `bin/datastore-console` with the UI embedded. Copy that binary to run it on a compatible operating system and CPU architecture. The runtime requires neither Go nor Node.js. For example, start a fresh local Firestore emulator in one terminal:

```sh
gcloud --project=datastore-console-local emulators firestore start \
  --database-mode=datastore-mode --host-port=127.0.0.1:8081
```

Then start the console in another:

```sh
DATASTORE_EMULATOR_HOST=127.0.0.1:8081 \
DATASTORE_PROJECT_ID=datastore-console-local \
./bin/datastore-console
```

Open <http://127.0.0.1:8080>.

| Environment variable | Description |
| --- | --- |
| `DATASTORE_EMULATOR_HOST` | Required emulator endpoint as `host:port`, without a URL scheme. |
| `DATASTORE_PROJECT_ID` | Required explicit project ID. Use the same ID as the emulator and the clients that write its data. |
| `HTTP_ADDR` | HTTP listener. Defaults to `127.0.0.1:8080` directly and `0.0.0.0:8080` inside the image. Keep Docker port publishing on loopback. |
| `COMPOSE_CONSOLE_PORT` | Compose sets this automatically from `CONSOLE_PORT`. With `docker run -p 127.0.0.1:9000:8080`, add `-e COMPOSE_CONSOLE_PORT=9000` to allow both `localhost` and `127.0.0.1` on port 9000. Leave unset when running the binary directly. This does not change the listener. |
| `DEV_HTTP_ADDR` | Optional development setting. Allows requests through the Vite proxy using its browser-facing Host and Origin. It accepts a loopback IP and port only, for example `127.0.0.1:5173`. `make dev` sets it automatically. |

Both Datastore settings are checked at startup. Connections use the specified emulator endpoint without credentials. The legacy Datastore emulator has best-effort compatibility.

## Build version

The header shows the version returned by `GET /api/status`. Compose runs the version already embedded in the selected image. For `make build`, `make docker` and `docker build`, an explicit `VERSION` takes priority. Otherwise, `make version` selects the highest `vX.Y.Z` tag pointing directly at HEAD, or `dev` if no matching tag or Git metadata is available. Go embeds the value at link time. Running the binary requires no Git. `make dev` uses `dev`.

Build from the repository root with BuildKit. The builder reads Git refs and objects (including repository history) through a read-only mount. Use a trusted builder. The builder uses Git and Make from the Go build image. The context excludes .git/config, but the object database can contain previously committed secrets. Only the executable enters the final image. For source archives or linked worktrees without a local Git object database, pass `VERSION` explicitly.

### Local console image

In the repository root, add this line to `.env`:

```dotenv
CONSOLE_IMAGE=datastore-console:local
```

Rebuild after source changes and let Compose recreate the console. Skip `docker compose pull` for the local image.

```sh
make docker
docker compose up -d
```

To override the version at build time, choose one of these commands:

```sh
make build VERSION=v1.2.3
make docker VERSION=v1.2.3
docker build --build-arg VERSION=v1.2.3 -t datastore-console:local .
```

## Browse and edit entities

Choose a Namespace and Kind, then click a row to open its details. Use Refresh after writing data from another client. Sorting uses Datastore indexes. Entities without the sort property or with an unindexed value for that property may be absent from the sorted results.

| Editable type | Input |
| --- | --- |
| String | Text. Editing in a multiline field normalizes CRLF and CR line endings to LF. |
| Integer | Decimal integer within the signed 64-bit range. |
| Double | Finite number. |
| Boolean | True or False. |
| Timestamp | RFC 3339 timestamp. |

Edit arrays and embedded entities as JSON. Keep the original property names, types, array lengths and element types. Numeric JSON editing requires a browser that supports `JSON.parse` reviver `context.source`, such as current Chromium.

Keys, property names, types, index settings, Null, Blob and GeoPoint values are read-only. Save applies changed values while preserving the stored types, index settings, and other properties. Cancel discards unsaved edits. Coordinate with other writers when editing the same Entity. The console does not detect concurrent changes between opening the editor and saving.

## Delete entities

Use Delete from the detail dialog, Delete Selected for the current page's checked rows, or Delete All for the entire selected Namespace and Kind. Every operation asks for confirmation. Delete All includes rows outside the current page and sort results.

Use Filter to combine indexed properties seen on loaded pages with AND. Run query applies your changes. While filtering, Delete Matching replaces Delete All and uses the applied filters and sort across all pages. Unsubmitted edits do not change the deletion scope. The selected type controls how the comparison value is parsed. Datastore may also match other types or array elements under the same property name. Check the results before confirming.

Stop external writes to the target Kind during Delete All or Delete Matching. The console deletes in batches of up to 500 entities with a 60-second timeout for the operation. If a batch fails or the operation times out, earlier batches can already be committed. Check the refreshed list for remaining entities and repeat the operation if needed. There is no automatic retry, rollback, or Undo.

## Develop and test

Install the dependencies with `npm --prefix frontend ci`, set the two Datastore variables, and run `make dev`. Open <http://127.0.0.1:5173>. Vite proxies the API to `127.0.0.1:8080`. This development build does not need built frontend assets.

- `make generate` regenerates the tracked Go and TypeScript API bindings from OpenAPI.
- `make test` runs Go tests, TypeScript type checking, and frontend tests. After `make build`, run `(cd backend && go test -tags embed_ui ./web)` to check embedded asset and API routing.
- `make test-emulator` starts a disposable Firestore emulator in Datastore mode using Docker. Alternatively start it with a local Google Cloud CLI using `make test-emulator-host`. In a second terminal run `TEST_DATASTORE_EMULATOR_HOST=127.0.0.1:18081 make test` to include the integration tests. Use a dedicated test emulator. The tests write and delete data in project `datastore-console-test`.
- `make clean` removes the frontend bundles and distribution binary. Generated API bindings stay tracked.

### Test distribution without publishing

Run these checks from the repository root with a Buildx builder that supports multiple platforms. Use a fresh output path.

```sh
docker buildx build --platform linux/amd64,linux/arm64 --build-arg VERSION=v0.4.2 --output type=oci,dest=console-test.tar .
```

Check the OCI archive for both platforms. Run `docker compose config --images` with `CONSOLE_IMAGE` unset and again with the local override in `.env`. Expect the default GHCR image and the local image respectively. To test startup, copy only `compose.yaml` into a fresh directory, use the local image built with `make docker VERSION=v0.4.2`, and set a dedicated project ID and unused ports in its `.env`. Start both services, verify the header shows `v0.4.2`, then run `docker compose down`.

## Publish a console image

1. After merging and testing, check out the approved commit on an up-to-date `main`. Choose an unused stable version greater than the existing releases. For example, run `git tag v0.4.2` and `git push origin refs/tags/v0.4.2` with your chosen version. Keep release tags in place and restrict their creation to trusted maintainers.
2. Check **Actions → Publish console image**. Only pushes of `vX.Y.Z` tags publish images. The workflow uses the repository's temporary `GITHUB_TOKEN` to push both Linux platforms to GHCR under the Git tag. Only the highest stable Git tag updates `latest`. If its build fails, rerun that workflow. No personal token or GitHub Release is required.
3. On first publication, open the owner's **Packages → datastore-console → Package settings**. Under **Danger Zone → Change visibility**, select **Public**, enter the package name if prompted and confirm. This makes the package publicly downloadable. Check that the source repository is linked.
4. Verify both tags with `docker buildx imagetools inspect ghcr.io/taknb2nch/datastore-console:v0.4.2` and the equivalent command for `latest`. Check for `linux/amd64` and `linux/arm64`. Build attestations may also appear as `unknown/unknown`. From a signed-out Docker client, follow the Compose instructions and check the version in the console header.

## License

MIT License. See [LICENSE](LICENSE) for details.
