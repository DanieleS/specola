# specola-runner

The **runner** runs Specola's page backends: the server code that ships
inside an SPA bundle under `.specola/` and that a page reaches with
`specola.fetch`. It is a small Node service, separate from Specola's Go
binary and **optional**: without it Specola works as before and says
plainly that backends are off. The contract it implements is
[`docs/page-backends.md`](../docs/page-backends.md); this file is about
running it.

- One **worker process per page**, running the page's current version,
  started on the first request, stopped after 5 minutes idle.
- Each page gets a shared SQLite database (`ctx.db`), one per user
  (`ctx.userDb`) and a content-addressed file store (`ctx.files`), on the
  runner's volume.
- Only the current version runs. When a newer version arrives, the runner
  snapshots the page's data, starts the new worker and lets the old one
  finish what it was doing; an older version answers `409 superseded`.
- A backend log per page (last 1000 lines, in memory): console output,
  uncaught errors with their stack, crashes, timeouts, worker starts and
  stops, version switches, snapshots, restores, imports and wipes.
- The page's data lifecycle: snapshots (on a version switch, daily after a
  call, by hand, and before a restore, an import or a wipe), restore,
  export and import as a zip, wipe, each user's own data (download,
  delete) and purge.
- **Secrets** (`ctx.secrets`): the values Specola sends with each call, only
  the names the version's manifest declares.
- An **egress proxy**: a backend's `fetch` reaches only the hosts its
  manifest's `egress` allows, and never a private address.
- **Push** (`ctx.publish`): posted to Specola, which delivers it to the
  page's open event streams.
- **Scheduled runs**: Specola keeps the schedule and calls `POST
  /scheduled`; the runner runs the entry's `scheduled(event, ctx)`.
- Read-only SQL on a page's shared database, for MCP's `backend_query`.
- **Dependencies**: the npm packages a version's manifest lists under
  `dependencies` (native addons above all, such as `better-sqlite3`), which
  the build leaves out of the bundle. The runner installs them with pnpm
  for its own platform and Node, once per set of packages, and the worker
  resolves them by name.

No npm dependencies and no build step: Node built-ins only (`node:sqlite`,
`node:http`, `child_process`); pnpm (in the image) only installs the
backends' own dependencies. Runs on Node ≥ 22.21 on 22.x, or ≥ 24.5:
it refuses to start on older releases, whose workers would ignore the
egress proxy. The image is `node:24-slim`.

## Running it

```sh
docker build -t ghcr.io/danieles/specola-runner:latest runner
```

`docker-compose.yaml` at the root has a commented-out `runner` service and
volume. Locally:

```sh
SPECOLA_URL=http://localhost:8080 SPECOLA_RUNNER_TOKEN=… RUNNER_DATA_DIR=./data npm start
```

Specola then needs `SPECOLA_RUNNER_URL` (e.g. `http://runner:8081`), the
same `SPECOLA_RUNNER_TOKEN`, and `SPECOLA_SECRETS_KEY` (see
`specola.env.example`).

| Variable | Default | Meaning |
| --- | --- | --- |
| `SPECOLA_URL` | (required) | Specola's internal base URL, where the runner fetches code |
| `SPECOLA_RUNNER_TOKEN` | (required, ≥ 16 chars) | Shared bearer for the internal API, both directions |
| `RUNNER_LISTEN` | `:8081` | `[host]:port` to listen on |
| `RUNNER_DATA_DIR` | `/data` | The volume: code cache, page data, snapshots |
| `RUNNER_MAX_BODY_BYTES` | 25 MiB | Request body |
| `RUNNER_MAX_RESPONSE_BYTES` | 100 MiB | Response body (streamed; cut past it) |
| `RUNNER_FIRST_BYTE_TIMEOUT_MS` | 30000 | Until the handler returns its `Response` (else `504 backend-timeout`) |
| `RUNNER_REQUEST_TIMEOUT_MS` | 300000 | Whole request, `waitUntil` work included |
| `RUNNER_WORKER_MEMORY_MB` | 256 | A worker's heap (`--max-old-space-size`) |
| `RUNNER_WORKER_CONCURRENCY` | 32 | Requests a worker handles at once (more answer `429`) |
| `RUNNER_PAGE_DISK_BYTES` | 1 GiB | A page's databases and files, snapshots excluded. Databases get a SQLite `max_page_count` from it (writes past it fail with "database or disk is full"); `files.put` refuses with `QuotaExceededError` |
| `RUNNER_IDLE_TIMEOUT_MS` | 300000 | An idle worker stops after this |
| `RUNNER_SNAPSHOT_DISK_BYTES` | 2 GiB | A page's snapshots; past it the oldest automatic ones go first (the newest is always kept, manual ones never go: a manual one that does not fit is refused) |
| `RUNNER_DEPS` | `on` | `off`: a backend whose manifest has `dependencies` answers `500 backend-error` instead of having them installed |
| `RUNNER_PNPM` | `pnpm` | The pnpm command that installs dependencies |
| `RUNNER_NPM_REGISTRY` | npm's | Registry the installs use (a mirror, a private registry); `npm_config_*` variables and the proxy variables of the runner's environment reach pnpm too |
| `RUNNER_DEPS_INSTALL_TIMEOUT_MS` | 300000 | One install; past it, it is killed and fails |
| `RUNNER_DEPS_RETENTION_DAYS` | 30 | An install no version used this long is removed (and installed again if needed) |
| `RUNNER_EGRESS_ALLOW_LOOPBACK_FOR_TESTS` | unset | **Tests only.** `1` lets the egress proxy connect a host on a page's `egress` list that resolves to loopback, on any port, so an end-to-end test (`e2e/backends.mjs`) can serve the "outside" host itself. Every other egress rule stays. The runner refuses to start with it under `NODE_ENV=production`, and warns when it is set |

Fixed, for now: a scheduled run gets 5 minutes; a page publishes at most
50 pushes a second, of at most 7 KiB of JSON each; a query stops after 5 s
and returns at most 1000 rows / 1 MiB.

Back up the volume along with Specola's database: page data lives only
here, and snapshots are on the same volume.

## How Specola talks to it

Plain HTTP on a private network, `Authorization: Bearer
$SPECOLA_RUNNER_TOKEN` on every request, both ways (wire formats in the
contract, "Wire formats (exact)"):

| Call | What |
| --- | --- |
| `POST /invoke` | Run a page's `fetch` handler. The head is base64url JSON in `X-Specola-Invoke` (page, version, code hash, user, role, secrets, egress, request); the body is the request body, streamed. The answer is the handler's status, headers and streamed body, or a runner error (`X-Specola-Error` + `{"error","message","ref"?}`) |
| `POST /scheduled` | Run a page's `scheduled(event, ctx)`. The same head with `event: {name, scheduledTime}` instead of `request`, `user: null`, `role: "cron"`; no body. Answers, once the handler settles (at most 5 minutes), `{"status":"ok"\|"no-handler"\|"error"\|"timeout","ref"?}`; `ref` names the log line. The version rules and maintenance of a call apply (`409 superseded`, `503 backend-unavailable`) |
| `GET /logs?page=…&since=…` | The page's backend log, oldest first |
| `GET /health` | `{"ok":true,"version":…}`; Specola polls it for "available" |
| runner → `GET {SPECOLA_URL}/internal/runner/code/{versionId}` | A version's `.specola/` files. The runner recomputes their hash, refuses a mismatch, and caches them under `code/{hash}/` |
| runner → `POST {SPECOLA_URL}/internal/runner/publish` | A push: `{"page","topic","data","to"?}` → 204 |
| `POST /pages/{id}/query` | `{sql, params?}` → `{columns, rows, truncated}`: one read-only statement on the page's `shared.sqlite`, in a short-lived child process with read access to that file only, stopped after 5 s (`504 backend-timeout`); `404 no-data` when the page has no shared database, `400 bad-request` for anything but one read-only statement |
| `GET /pages/{id}/data` | `{usage:{pageBytes, pageLimit, snapshotBytes, snapshotLimit}, snapshots}`, newest first |
| `POST /pages/{id}/snapshots` | `{kind:"manual", label}` → 201 snapshot; 409 `too-many-snapshots` past 10, 409 `snapshot-quota` past the budget |
| `DELETE /pages/{id}/snapshots/{sid}` | Manual ones only (409 `not-manual`) → 204 |
| `POST /pages/{id}/snapshots/{sid}/restore` | → `{before}`: the snapshot taken first. `X-Specola-Version`: the page's current version in specola |
| `GET /pages/{id}/export?title=…&version=…` | The zip (`manifest.json`, `shared.sqlite`, `files/index.json`, `files/data/<key>`), streamed; the manifest names the page with the title and version given |
| `PUT /pages/{id}/import` | The zip (≤ 1 GiB) → `{before}`; 400 `bad-import` naming what is wrong, nothing changed |
| `POST /pages/{id}/wipe` | `{scope:"shared"\|"users"}` → `{before}` |
| `GET` / `DELETE /pages/{id}/my-data` | The `X-Specola-Sub` user's database (404 `no-data`) / delete it, live and in every snapshot → 204 |
| `DELETE /pages/{id}` | Purge: data, snapshots, state and log → 204, also when there was nothing |

A missing or wrong token answers `401 unauthorized` everywhere. Page ids
and snapshot ids are checked against their exact forms before anything
becomes a path (400 `bad-request`).

Restore, import, wipe and purge take the page **offline** while they run:
new calls wait (up to the first-byte timeout, then `503
backend-unavailable`), the worker drains and stops, the work is done, and
the next call starts a fresh worker. An import is read, checked and built
aside first, so a bad zip never takes the page offline. "Delete my data"
does not take the page offline: the worker closes and deletes that user's
database itself, in one step, so the other users' calls go on.

What a restore, an import or a wipe replaces is built complete under
`swap/{pageId}/new/` first (nothing of the page changes if that fails),
then `swap/{pageId}/journal.json` is written and the databases are swapped
in by renames. A runner that dies after the journal finishes the swap the
next time it loads the page; one that dies before it drops it.

Exports, imports and "my data" downloads each hold a copy of up to a
page's data while they stream: at most 2 run at once per page and 8 in all
(more answer `429 too-many-requests`).

A restore sent with an `X-Specola-Version` newer than the version the
runner runs marks the data as restored for that version (in the state
file). That is what restoring a version with its data from the history
does: the version first, then its snapshot, before the new version's first
call. Until that version runs, calls of older ones answer `409 superseded`
(they would run old code on the restored data), and the switch to it takes
no version snapshot: the data is not what the leaving version left (its
own is in the before-restore snapshot). A restore for the version already
running (from the panel) marks nothing: the restored data is that
version's, and the next switch snapshots it as usual.

Node's own time limit for receiving a request is 2 hours, so a 1 GiB import
uploaded slowly through specola is not cut; calls keep their own limits.

A scheduled run counts as the page's activity like a call: it keeps the
worker from going idle, and a daily snapshot follows it when the newest is
a day old. Its outcome is in the backend log (`scheduled job "nightly": ok
(12 ms)`). An exception answers `error` with the `ref` of its stack; a run
still going at 5 minutes answers `timeout` and no longer counts (a worker
that does not even answer a ping then is killed); a worker that crashes
answers `error`. `waitUntil` work after it keeps the worker busy but does
not hold the answer.

### Push

`ctx.publish(topic, data, {to})` throws a `TypeError` for a topic that is
not 1–128 of `A-Z a-z 0-9 _ . : / -`, data that is not JSON-serialisable or
is over 7 KiB serialised, or a `to` that is not a string. Otherwise it
returns at once: the worker hands the push to the runner, which queues it
and posts it to Specola (up to 4 at once, retrying a failure or a 5xx/429 up
to 5 times with backoff from 200 ms). Delivery is best effort: past 50 a
second per page (a token bucket), past a full queue, or once Specola
refuses or keeps failing, a push is dropped, with at most one line a second
of each kind in the backend log.

## Data layout

```
/data/code/{codeHash}/…                      extracted .specola/ files, read-only
/data/state/{pageId}.json                    the version the page runs, and the version its data was restored for (outside the page's reach)
/data/pages/{pageId}/shared.sqlite           ctx.db
/data/pages/{pageId}/users/{sha256(sub)}.sqlite   ctx.userDb
/data/pages/{pageId}/files.sqlite            ctx.files index
/data/pages/{pageId}/files/blobs/{sha256}    ctx.files contents
/data/snapshots/{pageId}/{id}/               a snapshot and its meta.json (outside the page's reach)
/data/swap/{pageId}/                         the data a restore, import or wipe swaps in, and its journal
/data/pages/{pageId}/data/                   ctx.dataDir: files the code opens by path
/data/tmp/                                   imports and downloads in progress (emptied at start)
/data/deps/{key}/node_modules/…              dependencies installed for a set of packages, platform and Node ABI
/data/deps/.store/                           pnpm's content-addressed store (installs hard-link from it)
/data/deps/.home/                            pnpm's own home, cache and state
```

### Dependencies

A version whose `backend.json` has `"dependencies": {"better-sqlite3":
"12.4.1"}` (exact versions; the plugin pins them from the project) runs
once they are installed. The install is `pnpm install --prod` in
`deps/.tmp-*`, renamed to `deps/{key}` when it succeeds, so a directory
there is complete. `key` hashes the packages, the platform
(`linux-x64-glibc`) and the Node ABI: pages with the same dependencies
share one install, and a runner image with a new Node installs again
instead of loading addons built for another ABI. Install scripts run
(`dangerously-allow-all-builds`), as native packages fetch or build their
binary in one; pnpm gets `HOME` under `deps/.home`, the proxy and `npm_config_*`
variables of the runner's environment, and never the runner's token.

Specola asks for the install when the version is published (`POST
/prepare?wait=<ms>`, see the contract), so calls find it done. A call
whose install isn't there (still going, removed after its retention, an
emptied volume) installs it as a fallback: it waits up to the first-byte
timeout, then answers `503 backend-unavailable` ("being installed; retry")
while the install goes on. Progress, the time it took and, on failure, the end of
pnpm's output are in the page's backend log; a failed install is not
tried again for 10 minutes (or until the runner restarts). `GET /health`
says `dependencies: {enabled, platform, node, abi}`.

Packages with prebuilt binaries for the platform (`better-sqlite3`,
`sharp`, `argon2`, `bcrypt`, …) need only the registry and the hosts their
prebuilds come from (GitHub releases for most). Others compile with
node-gyp, which needs the toolchain image: `docker build --build-arg
TOOLCHAIN=1`.

Every use of an install (a prepare, a worker's calls) writes
`deps/{key}/.used`, at most hourly. At start and daily, installs unused
for `RUNNER_DEPS_RETENTION_DAYS` (30) are removed and `pnpm store prune`
drops the packages no install links any more. `deps/{key}` directories can
also be deleted by hand at any time: they are installed again on demand.

A snapshot id is `<UTC stamp>-<kind>`, plus `-v<N>` for a version one
(`20261125T101500Z-version-v3`, `20261126T080000Z-daily`,
`20261126T091200Z-manual`, `…-before-restore`, `…-before-import`,
`…-before-wipe`). Kept: the last 5 version snapshots, 7 daily ones, 5 of
the three before-* kinds together, and up to 10 manual ones. Step 1's
version snapshots (`20261125T101500.123Z-v3`) are read as version
snapshots and renamed, with a `meta.json`, at start.

Snapshots hold copies of the databases (and the file index) and of
`data/` (SQLite files there with `VACUUM INTO`, others byte for byte); the file
store's blobs stay in the page's directory and are deleted only when
neither the live index nor a snapshot names them. While an export streams,
a `.tmp-export-*` directory under the page's snapshots holds its copies and
keeps every blob it names.

A blob that only snapshots name (the files a wipe or an import replaced)
counts against the snapshots' budget, not the page's quota: the page's
usage is everything under its directory less those blobs, and snapshot
retention, which frees them, counts them once with the snapshots that name
them.

A database the page's code broke (one that SQLite says is not a database,
or malformed) is left out of a snapshot with a warning in the backend log,
so it can't block version switches for good. Besides `data/`, only the databases the runner
creates are snapshotted; anything else the code writes in its directory
(outside `ctx.dataDir`) is its own.

## Security model

**The runner is for an instance among trusted people.** Anyone who can
publish a bundle can run Node code on it. What it does is keep accidents
contained and pages from stepping on each other:

- Each page runs in its own process, under Node's **permission model**:
  `--permission`, reading only its code directory, its page directory, its
  snapshots and the worker's own bootstrap files, writing only its page
  directory (so not its snapshots, which must survive its bugs); no
  child processes, worker threads, native addons or WASI. A version that
  declares `dependencies` also reads its install and **may load native
  addons** (`--allow-addons`): native code is outside the permission
  model, so such a backend can reach whatever the runner's user can. A backend that
  opens `node:sqlite` itself is held to its page directory too (Node 22's
  `node:sqlite` does not consult the permission model, so the worker routes
  it through a guard; the guard needs `module.registerHooks`, Node ≥ 22.15).
- A worker's environment is empty but for `TZ`, `NODE_ENV`, `LANG` and the
  proxy settings below: the runner's token never reaches page code.
- **Egress proxy.** The runner listens on `127.0.0.1:<random port>` for its
  workers' outbound HTTP. Each worker gets `NODE_USE_ENV_PROXY=1`,
  `HTTP_PROXY`/`HTTPS_PROXY` = `http://w-<id>:<random token>@127.0.0.1:<port>`
  and an empty `NO_PROXY`, so the global `fetch` and `http`/`https`
  requests go through the proxy, localhost included (Node ≥ 22.21 and ≥ 24.5 honour
  `NODE_USE_ENV_PROXY` for both; the runner refuses to start on older releases,
  and the tests check it). The credential says which worker,
  so which page and which `egress` list; it stops working when the worker
  exits. The proxy allows `CONNECT` to port 443 or 80 and plain HTTP to port
  80 for listed hosts only (`*.example.com` matches subdomains, not
  `example.com`), refuses IP literals, resolves names itself, refuses a name
  with any loopback, private, link-local, CGNAT, ULA, multicast,
  unspecified or metadata address, and connects to an address it checked
  (no DNS rebinding). A refusal is a `403` (for `https`, `fetch` fails) and
  a line `egress refused: <host>:<port> (<reason>)` in the backend log; a
  bad credential is `407`.
- Limits per request (time, body sizes), per worker (heap, concurrency,
  output lines, start time) and per page (disk: files written with `node:fs`
  directly count against it but are not refused). A worker that runs out of memory, crashes or stops
  answering is killed; its requests answer `502 backend-crashed` and the next
  request gets a fresh worker.
- What a worker sends over IPC is treated as input: page code can call
  `process.send` itself, and a malformed message fails its request, never
  the runner.

What is **not** defended against (by design, see the contract's "Trust
model"): a deliberately malicious author. In particular:

- **Raw sockets** (`node:net`, `node:tls`) bypass the egress proxy, which
  holds the global `fetch` and `http`/`https` requests only. Workers and the proxy share the runner's
  container, so the way to close it is the container's own egress policy:
  allow the runner's container to reach only Specola, DNS and the hosts the
  instance's pages need (the union of their `egress` lists, on 80/443),
  e.g. a Kubernetes `NetworkPolicy` with `policyTypes: [Egress]`, or a
  Docker network with no route out plus an outbound firewall. Then a raw
  socket reaches nothing beyond those hosts and Specola (whose internal API
  needs the token); the proxy still keeps each page to its own list and
  away from private addresses.
- CPU exhaustion within the limits, reading other
  processes' memory or `/proc` details the OS exposes, SQL `ATTACH` of a
  database path outside the page directory, side channels.
- Pages that share the runner share its CPU and its volume's I/O.
- **Dependencies' install scripts** run as the runner's user, outside any
  worker, and native addons ignore the permission model. `RUNNER_DEPS=off`
  closes both. A container egress policy must let pnpm reach the registry
  and the prebuild hosts (or point `RUNNER_NPM_REGISTRY` at a mirror).

An operator who wants more puts the runner container behind a network
policy and an OS-level sandbox (gVisor, a seccomp profile, a separate VM);
nothing in the runner prevents that.

## Development

```sh
cd runner && npm test     # node --test test/*.test.js
```

The tests start a fake Specola serving code and a runner on random ports,
with real worker processes.
