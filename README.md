# Eden: pull requests for running machines

Fork a [Virtax](https://virtax.dev/) machine, let agents or people work in each fork, then see what changed, merge the changes and verify the result.

> **Status:** platform proof is working on a test Virtax 0.1.22 cluster. The `history/` service (storage, blobs, identity, lineage, diff/merge planner, Postgres capture) and the platform (CLI, `virtax-sessiond`, Apply/RunTests, error envelopes) are implemented; the remaining work is tracked in [Remaining before submission](#remaining-before-submission-tracked-checklist).

`Eden` is the project name. The in-machine daemon is `virtax-sessiond`.

## Why

Virtax can fork a running machine, so several agents can start from the same live state. Their results then sit in separate machines.

Git can merge the code. It does not record that one fork added a database column, another installed a library and a third started a new worker. `Eden` records those changes and merges them.

## How it looks

CLI (git-style; implemented in `platform/internal/cli`):

```bash
eden checkpoint web -m "base"   # capture a Virtax point with a history entry
eden fork base agent-a
eden fork base agent-b
eden commit agent-a -m "add retry count"
eden commit agent-b -m "add email worker"
eden status agent-a
eden log agent-a --oneline
eden diff agent-a agent-b --stat
eden merge agent-a agent-b --into main --dry-run
eden merge agent-a agent-b --into main
```

`eden` keeps the Eden nouns (`checkpoint`, `fork`) and mirrors git flags and UX
(`commit -m`, `status`, `log --oneline`, `diff --stat`, `merge --dry-run`, `-h/--help`).
The machine is a positional argument. `eden fork` takes a Virtax point id
(`pnt_...`) directly, or an Eden checkpoint id (`cp_...`) with
`--machine <a-running-machine>` to resolve it through `sessiond.Checkpoint`.

## Concepts

| Term | Meaning |
| --- | --- |
| Base | The point both forks started from |
| Commit | One recorded step: who, why, and what changed |
| Checkpoint | A commit paired with a Virtax point |
| Untracked | A real change that no commit explains |
| Conflict | Both forks changed the same item differently |

### A commit

```yaml
id: c3
parent: c2
actor: agent-a
why: "fix checkout 500"
ran: "npm run migrate"   # context only, never replayed
changes:
  files: [{path: src/checkout.js, before: 9f2a, after: 41bc}]
  packages: []
  database: [{table: orders, add_column: retry_count, migration: 004_retry.sql}]
  services: [{name: api, action: restarted}]
tests: passed
```

File contents are stored by hash, as in Git.

**Rule:** merges apply recorded changes. They never rerun commands, because a rerun can give a different result.

## Architecture

```mermaid
flowchart LR
  CLI["eden CLI"] -->|Virtax SDK| API["Virtax control API"]
  API --> A["fork A: app + sessiond"]
  API --> B["fork B: app + sessiond"]
  A --> H["history service (host service)"]
  B --> H
  CLI -->|calls guest service| A
  CLI -->|calls guest service| B
```

### `virtax-sessiond` (guest service)

A [Virtax guest service](https://docs.virtax.dev/setup/services.md) that runs inside each tracked machine. Guest services work on `oci` machines only.

| Virtax hook | What `sessiond` does |
| --- | --- |
| `before-capture` | Seals the pending commit and writes a checkpoint ID to disk |
| `after-start-from-point` | Reconnects, takes a new session identity and records the inherited checkpoint ID as its parent |
| `after-wake` | Reconnects |

Init waits 5 seconds for a hook answer, and a capture continues without one. So `sessiond` collects changes as work happens and only seals them in the hook. A checkpoint with a missing seal is marked incomplete and cannot be used as a merge input.

### History service (host service)

- Stores commits, file contents, fork lineage and the live event feed.
- Machines reach it at one fixed address, even with internet egress off.
- It identifies the calling machine by source address, so a fork cannot reuse its parent's identity.
- Virtax runs one copy of a host service per worker. The first version supports a single worker.

## Repository layout

One Go module at the repo root (`module eden`). Contracts live in `shared/`.
Each engineer works in a separate folder so changes do not collide: `history/`
for James and `platform/` for Joshua.

```text
Eden/
├── go.mod                          # module eden
├── README.md  PLAN.md
├── shared/                         # contracts, agreed first by both
│   ├── types.go                    # Commit, Checkpoint, ChangeSet, MergePlan, Conflict, ...
│   ├── rpc.go                      # history HTTP + sessiond call contracts
│   ├── manifest.go                 # eden.yaml structs, parser and validation
│   └── fixtures/                   # base/fork-a/fork-b/conflict samples
├── history/                        # James (Engineer 1)
│   └── db.go                       # SQLite store (HTTP server, merge engine, pg capture pending)
└── platform/                       # Joshua (Engineer 2)
    ├── cmd/eden/main.go            # CLI entrypoint
    ├── cmd/virtax-sessiond/main.go # guest service entrypoint
    ├── internal/
    │   ├── cli/                    # status, commit, checkpoint, fork, log, diff, merge
    │   ├── virtax/                 # Virtax control API client + generated bindings
    │   ├── capture/                # file/package/service/migration snapshot + diff
    │   ├── sessiond/               # guest service, state, history HTTP client
    │   ├── hooks/                  # hook scaffold
    │   └── sessiond/pb/            # generated eden.sessiond bindings
    ├── proto/virtax/               # vendored Virtax 0.1.22 protos
    ├── proto/eden/sessiond.proto   # CLI -> sessiond calls (JSON envelopes)
    ├── examples/                   # sample eden.yaml + demo app
    ├── image/                      # virtax-sessiond guest-service Containerfile
    ├── deploy/                     # cluster.toml.example
    └── scripts/                    # build.sh, gen-proto.sh, install-server.sh, demo.sh
```

Rules:

- `shared/` is the only package imported by both sides; change it by agreement.
- Each engineer commits only inside their own folder (`history/` or `platform/`).
- The CLI never imports `history/`; it reaches `sessiond` through Virtax `Inside/Call`.
- `sessiond` talks to the history service over HTTP using the `shared/rpc.go` contracts.

## Implementation status and contract sync

### Platform (Engineer 2) — working on the test cluster

The platform runs end to end against Virtax 0.1.22 and the `eden-history`
host service (see the remaining checklist below for the final `historyd`
deployment pass):

- **Virtax integration**: vendored 0.1.22 protos + `platform/scripts/gen-proto.sh`;
  Go client in `platform/internal/virtax` (`CapturePoint`, `WaitPointReady`,
  `CopyDisk`, `Fork`, `CallGuest` via `Inside/Call`).
- **`virtax-sessiond`**: one gRPC server on Virtax's socket, serving
  `virtax.init.Guest` (`Configure`, `Hook`) and `eden.sessiond.Sessiond`
  (`Status`, `Commit`, `Seal`, `Apply`, `RunTests`, `History`, `Diff`, `MergePlan`, `Checkpoint`).
  - config JSON per machine: `{"manifest":"/app/eden.yaml","history":"http://169.254.169.254","stateDir":"/var/lib/eden","env":{"DATABASE_URL":"..."}}`.
    Virtax starts guest services with a clean env, so put machine env vars in
    `env`; `Configure` sets them in sessiond so history, manifest services,
    `Apply`, `RunTests` and Postgres capture all see them.
  - state in `<stateDir>/state.json`; staged blobs in `<stateDir>/pending/<checkpointId>/`
- **Capture** (`platform/internal/capture`): walks manifest paths (skips `.git`
  and `node_modules`), SHA-256 hashes files, detects Git worktrees, parses npm
  `package-lock.json`/`npm-shrinkwrap.json`, captures `migrations/*.sql`, and
  diffs `eden.yaml` services. Paths are relative to the manifest root (e.g.
  `src/checkout.js`); lockfiles and migrations are excluded from `changes.files`
  and appear in `lockfiles` / `database.migrations`.
- **Two-phase checkpoint flow** (important):
  1. `eden checkpoint|commit` calls Virtax `Machine/Capture`, which fires
     `before-capture`. `sessiond` scans, diffs vs baseline, stages blobs,
     writes the new baseline and a generated `cp_<hex>` id to disk, and remembers
     pending changes. No network I/O in the hook.
  2. After `Machine/Capture` returns the point id, the CLI calls `sessiond.Seal`
     with `{pointId, why}`. `sessiond` uploads blobs → commit → checkpoint to
     history, then clears pending. Commit ids are `c_<hex>`, actor `eden`.
  3. On a fork, `after-start-from-point` reads the inherited checkpoint id and
     records it as `parentCheckpointId`, resolves that checkpoint's commit id
     from history as `lastCommitId` (the point was taken before Seal wrote it),
     and resets the Postgres capture slot. `Status` computes live pending changes
     vs the inherited baseline.
- **CLI** (git-style, machine is positional): `status`, `commit -m`,
  `checkpoint -m`, `fork <point|cp_...> <name> [--machine <proxy>]`, `log [--oneline|--json]`,
  `diff <a> <b> [--stat] [--machine]`, `merge <a> <b> --into <name> [--dry-run] [--resolve ...]`.
  `sessiond.History` now returns both commits (`GET /v1/commits?machineId=`) and
  checkpoints, so `eden log` shows each commit's `why`/`tests` (newest first)
  paired with its checkpoint/point; `--oneline` prints one line per commit.
  `eden fork` accepts a Virtax `pnt_...` directly or an Eden `cp_...` resolved via
  `sessiond.Checkpoint` on the `--machine` proxy (tested in `fork_test.go` and live).
  `sessiond.Apply` (files, lockfiles, packages, migrations, rows, services using the proposed G5 vocabulary)
  and `sessiond.RunTests` are implemented and unit-tested with a fake runner/history.
  `eden merge <a> <b> --into <name> [--dry-run] [--resolve ...] [--machine] [--ignore-untracked]`:
  calls `sessiond.Status` on both forks first, turns uncommitted `PendingChanges` into
  `MergePlanRequest.UntrackedA/UntrackedB` (so the planner's `UNTRACKED_CHANGES` check
  blocks uncommitted work unless `--ignore-untracked` is set), and represents an untouched
  fork (no own checkpoint yet) by its `parentCheckpointId` so the real `FindCommonBase`
  can resolve it. `eden diff <a> <b>` uses the same `Status`/parent-checkpoint ref
  handling. `sessiond` proxies (`Diff`, `MergePlan`, `Checkpoint`) return history errors
  in response envelopes (`SessionDiffResponse`, `SessionMergePlanResponse`,
  `SessionCheckpointResponse` with `Error`/`Code`) because Virtax's `Inside/Call`
  hides guest gRPC error text; `eden merge` prints the untracked items and
  `--ignore-untracked` hint on `UNTRACKED_CHANGES`. It is a full orchestrator: `MergePlan` via sessiond → `sessiond.Checkpoint`
  resolves `baseCheckpointId` to its Virtax point → fork base → `Apply` → `RunTests` →
  capture and seal a checkpoint on the merged fork. A fork that fails to apply or pass tests
  is kept and reported; nothing is checkpointed. Covered by `merge_test.go` with a fake
  `vxClient`/sessiond (success order, dry-run, conflicts, missing point, apply/test/seal failures).
- **Demo app** (`platform/examples/demo-app`): Node + Postgres app (`src/db.js`,
  `src/server.js`, `src/worker.js`, `src/checkout.js`), `migrations/001_init.sql`
  (with `REPLICA IDENTITY FULL`), `test/checkout.test.js` (`node --test`), and
  `fork-changes/` for the merge scenario (fork A migration + retry code, fork B
  worker service). `platform/examples/eden.yaml` is the canonical manifest and
  `platform/deploy/cluster.toml.example` shows the Virtax 0.1.22 single-node
  cluster with `virtax-sessiond` and `eden-history` services.
- Tests: `go test ./...` passes for `capture`, `cli`, `sessiond` (including a
  fake-history Seal test and fork-baseline test). `shared/` and `history/` have
  no test files yet.

### History (Engineer 1) — current tree

`history/` is complete and verified across unit tests, `-race` integration
tests, a live 5-container Docker Postgres 16 suite, and a live multi-VM Boxd
cloud test:

- **Storage & blobs (`history/db.go`, `history/blobs.go`)**: SQLite WAL database
  (machines, commits, checkpoints, blob metadata, live event feed) and
  content-addressed SHA-256 disk blob store with integrity verification on read
  and write.
- **Caller identity (`history/whois.go`, `history/whois_virtax.go`)**: supports
  Virtax 0.1.22's `virtax.cluster.Hosted/WhoIs` gRPC lookup over `--worker`,
  HTTP `whoIs` (`--whois-url`), and an optional `staticWhois` fallback if guest
  traffic is NATed. Always resolves live caller IP and rejects spoofing with
  `403 IDENTITY_MISMATCH`.
- **`historyd` host service (`history/cmd/historyd/main.go`, `history/Dockerfile`)**:
  accepts Virtax's `--listen=<addr> --config=<json-file> --worker=<unix-socket>`
  flags (auto-appending `:80` when `--listen` is a bare IP like
  `169.254.169.254`), wires `WithDiffFunc` and `WithMergePlanFunc` live, and
  packages static `/bin/historyd` with `git` in `history/Dockerfile`.
- **Lineage & merge engine (`history/lineage.go`, `history/merge_text.go`,
  `history/diff.go`, `history/planner.go`)**: `ResolveCheckpoint` prefers the
  latest *complete* checkpoint and falls back to `machines.parent_checkpoint_id`
  for untouched forks; `FindCommonBase` detects `UNRELATED_MACHINES` and
  `INCOMPLETE_CHECKPOINT`; `Planner` enforces `UNTRACKED_CHANGES`, runs
  `git merge-file` for three-way text merges, detects file/package/port/migration/row
  conflicts, applies `--resolve` choices, and emits the G5 `MergeAction` vocabulary.
- **Postgres row capture & transactional merge (`history/pgcapture`,
  `history/db_merge.go`)**: importable `eden/history/pgcapture` package matching
  the G8 contract (`Start`, `Boundary`, `Since`, `Advance`, `ResetForFork`,
  `Close`), plus deterministic migration ordering and single-transaction
  `ApplyDBMergePostgres`.

#### Swapping in the real `eden-history` service (Engineer 2 handoff)

`historyd` now speaks Virtax's host-service protocol directly (`4c77df1`):
`--listen=<addr> --config=<json-file> --worker=<unix-socket>`, caller identity
through `virtax.cluster.Hosted/WhoIs`, `history/Dockerfile` with `git`, and
`ResolveCheckpoint` prefers the latest *complete* checkpoint and falls back to
`machines.parent_checkpoint_id` for untouched forks.

Still open on the history side: no committed `*_test.go` in `history/` or
`pgcapture` yet; G10 (`TestCommands` on `shared.MergePlan`) is the only open
shared contract (`sessiond.RunTests` uses the merged manifest's `test`); with
`Since` running up to the current WAL LSN, rows committed between
`before-capture` and `Seal` could be included after the point snapshot.

To replace the temporary mock history host service on the Virtax 0.1.22 cluster
with the real `historyd`:

1. **Pull latest `main`** so you have `history/whois_virtax.go`,
   `history/cmd/historyd/main.go`, `history/lineage.go`, and `history/Dockerfile`.
2. **Build and push the `eden-history` image** from the repo root (includes
   static `/bin/historyd` + `git` for `git merge-file`):

   ```sh
   docker build --platform linux/amd64 -f history/Dockerfile -t <your-registry>/eden-history:v1 .
   docker push <your-registry>/eden-history:v1
   ```

3. **Update `cluster.toml`** to point `eden-history` at the new image (matching
   `platform/deploy/cluster.toml.example`):

   ```toml
   [[cluster.host_services]]
   name = "eden-history"
   at = "169.254.169.254"
   image = "<your-registry>/eden-history:v1"
   command = ["/bin/historyd"]
   ```

   Virtax launches `/bin/historyd --listen=169.254.169.254 --config=<json-file> --worker=<unix-socket>`
   automatically. By default it binds `169.254.169.254:80`, stores SQLite/blobs
   in `./data` (or `"dataDir"` from the JSON config), and resolves callers via
   `virtax.cluster.Hosted/WhoIs` on `--worker`. Set the data dir with a TOML
   inline table so Virtax writes a JSON object to `config.json`:

   ```toml
   config = { dataDir = "/var/lib/virtax/services/host/eden-history/data" }
   ```

   (a quoted JSON string in `cluster.toml` is written as a JSON *string* and
   `historyd` rejects it). Prefer a directory outside the service `files/` dir,
   since `files/` is managed by Virtax and can be replaced on image updates.
   - *NAT fallback:* if guest → `169.254.169.254` traffic is NATed on the worker,
     add `"staticWhois": "<ip>=<machineId>,..."` to the host-service JSON config
     and `historyd` will automatically use it instead of `--worker`.
4. **Apply and verify on the cluster:**

   ```sh
   virtax-install up cluster.toml
   eden checkpoint web -m "base"
   eden fork <cp_base> agent-a --machine web
   eden fork <cp_base> agent-b --machine web
   # make changes in agent-a and agent-b, commit both, then:
   eden diff agent-a agent-b --machine agent-a
   eden merge agent-a agent-b --into main --dry-run
   eden merge agent-a agent-b --into main
   ```

5. **Postgres row capture:** `eden/history/pgcapture` is already wired into
   `platform/internal/sessiond/` (`pg.go`, `state.go`, `server.go`) on `main`
   (commit `01b03aa`), so rebuilding `virtax-sessiond` automatically includes
   live Postgres row capture — see item 2 in the checklist below for live
   verification status.

*(Only remaining open shared-contract question: G10 — whether to add `TestCommands` to `shared.MergePlan` or run the merged manifest's `test` command.)*

#### Remaining before submission (tracked checklist)

1. ~~**Deploy & re-verify real `historyd`**~~ — **done**: `historyd` deployed
   with `config = { dataDir = ... }` (Virtax WhoIs resolver fixed to use the
   standard raw-bytes gRPC codec) and verified live on `red-pine`:
   checkpoint → fork → commit → `eden diff` (both refs) →
   `UNTRACKED_CHANGES` + `--ignore-untracked` → `eden merge` (apply, tests
   passed, checkpoint) → `eden log`. Durable image registry remains in item 4.
2. ~~**Database merge end-to-end (live)**~~ — **done**: tracked machine with
   Postgres 15 (`wal_level=logical`), demo app, `.git` in `/app`;
   `pgcapture` → sessiond hooks → planner → `Apply` verified live on `red-pine`:
   fork A migration (`004_retry.sql`) + fork B row insert (captured with
   PK/values) → plan `run_migration` + `apply_row` → merge applied both with
   `psql`, tests passed, sealed checkpoint. Merged Postgres has
   `orders(..., retry_count)` and row `(1,'pending',100,0)`. Fixed in this pass:
   sessiond config `env` injection and fork parent-commit resolution (see
   Platform section).
3. **Remaining scenarios/utils** — live conflict + `--resolve`, package/lockfile
   merge and `install_package {removed:true}` are verified. Service add/remove
   actions were exercised live; update/restart exposed that the deployed
   sessiond used the base manifest and left child processes alive, so service
   process-level verification is still pending. Fixed manifest reload and
   process-group shutdown in `platform/internal/sessiond`, with regression tests;
   rebuild/redeploy sessiond and re-run the live service scenario. G10 is resolved below. Added
   focused migration-ordering and `pgcapture` parser/LSN tests; review remaining
   history coverage and re-check README claims.
4. **Demo machine/image + scripts** — tracked demo image (Git + Postgres + demo
   app), `install-server.sh`, `demo.sh`, durable image registry (`ttl.sh`
   expires in 24h).
5. **Delivery** — merged README final pass, scripted demo, 3-minute video,
   early submission before 2 Jan 23:59 CET.

### History HTTP API expected by `sessiond`

| Call | Body / path | Response |
| --- | --- | --- |
| `POST /v1/blobs` | raw file bytes (`application/octet-stream`) | `shared.PutBlobResponse` (`sha256`, `size`) |
| `GET /v1/blobs/{sha256}` | — | raw file bytes |
| `POST /v1/commits` | `shared.CreateCommitRequest` | any 2xx |
| `GET /v1/commits?machineId=` | — | `{"commits":[shared.Commit,...]}` |
| `POST /v1/checkpoints` | `shared.CreateCheckpointRequest` | any 2xx |
| `GET /v1/checkpoints/{id}` | — | `shared.Checkpoint` |
| `GET /v1/lineage/{machineId}` | — | `shared.LineageResponse` |
| `POST /v1/diff` | `shared.DiffRequest` | `shared.DiffResponse` |
| `POST /v1/merge/plan` | `shared.MergePlanRequest` | `shared.MergePlan` |

Bodies carry `machineId`; history must still identify the caller by source
address (`whoIs`) and reject mismatches (`IDENTITY_MISMATCH`). Errors use
`shared.APIError`.

### Contract sync — Engineer 1 (James) + Engineer 2 (Joshua)

These are the remaining shared-contract decisions; proposed shapes are what
`platform` will implement unless changed:

| # | Ask | Proposed resolution | Blocks |
| --- | --- | --- | --- |
| **G4** | Blob download + commit listing for history | **Resolved:** history serves `GET /v1/blobs/{sha256}` and `GET /v1/commits?machineId=`; `sessiond.Apply` downloads blobs and `sessiond.History`/`eden log` read commits. | — |
| **G5** | `MergeAction.Kind` vocabulary for `Apply` | Use `Target` + `Value` as: `write_file` (target relative path, `{sha256, executable}`), `delete_file`, `write_lockfile` (target path, `{sha256}`), `install_package` (target `"npm:name"`, `{version}`), `run_migration` (target path, `{sha256, orderKey}`), `apply_row` (target table, `shared.RowChange`), `add_service` (target name, `shared.ServiceSpec`), `remove_service`, `restart_service`. `MigrationsInOrder`/`ServicesToRestart` may stay as display/derived fields. | `sessiond.Apply`; `eden merge` apply |
| **G8** | Postgres capture package boundary (PLAN puts decoding inside `sessiond`, but `history/internal` is private to `history/`) | Export an importable package `eden/history/pgcapture` (or `shared/pgcapture`) with: `Start(ctx, dsn, dir) (*Capture, error)`, `Boundary(ctx) (lsn string, err error)` (recorded in `before-capture`), `Since(ctx, lsn) (rows []shared.RowChange, nextLSN string, err error)`, `Close()`. `sessiond` runs it in the background and calls `Boundary` in the hook. | Row capture/merge; `Database.Rows` |
| **G10** | Tests from base/A/B for verify | **Resolved:** run the merged fork's `test` command from its resulting `eden.yaml`. The merged manifest is the authoritative post-merge state; carrying base/A/B command lists would add contract and policy complexity without improving verification of what will run. `SessionRunTestsRequest.Commands` remains available for explicit overrides. | — |
| **G13** | Service capture/restart semantics | **Resolved for the hackathon:** `eden.yaml` changes produce `added`/`removed`/`updated`; changed specs restart from the merged manifest, added specs start, and removed services stop. `sessiond` owns declared service processes and logs under `<stateDir>/logs/<service>.log`. External process restarts with an unchanged manifest are not inferred or captured. Service update/restart and removal are not yet live-verified at the process level against the corrected sessiond image: the old deployed image used the base manifest and killed only the shell, not spawned children. The fix reloads the rewritten manifest and stops the service process group; the manifest-reload regression passes and the Linux process-group test cross-compiles, but could not be run on the server in this pass. A new-image live retest remains required. | Rebuild/redeploy sessiond; live service update/restart retest |
| **G14** | `Commit.Tests` source | `sessiond` stores the last `RunTests` result in state and writes it on the next commit/checkpoint; `unknown` until tests run. No test run inside `before-capture` (5 s budget). Confirm. | Commit records; failed-test handling |
| **G12** | `eden fork base` currently needs a Virtax point id (`pnt_...`) because a `cp_...` → `pointId` lookup is not in shared | **Resolved:** history serves `GET /v1/checkpoints/{id}` (returns the checkpoint including `pointId`); `sessiond.Checkpoint` proxies it; `eden merge` and `eden fork <cp_...> <name> --machine <proxy>` use it. `eden checkpoint`/`commit` print both `cp_...` and `pnt_...`. | README CLI sample `eden fork base agent-a` (needs a running proxy machine) |

## What gets tracked

| Kind | How changes are captured | How they merge |
| --- | --- | --- |
| Code | Git in the tracked folder | Three-way, line by line |
| Other files | Hashes of declared paths | Take the side that changed; both changed is a conflict |
| Packages | Installed package list and lockfiles | Union of additions; different versions conflict |
| Database schema | Migration files | Run in order on the merged machine |
| Database rows | Postgres [logical decoding](https://www.postgresql.org/docs/current/logicaldecoding.html) | Compared by primary key |
| Services | Manifest, processes and ports | Union; a port claimed twice is a conflict |

**Not tracked:** process memory, open connections, caches, logs, temp files and machine identity.

## The manifest

Each tracked machine declares what matters. Anything outside it is not merged.

```yaml
# eden.yaml
files:
  - /app
  - /etc/app
database:
  postgres: {url_env: DATABASE_URL}
services:
  - {name: api, start: "npm start", port: 8000}
  - {name: worker, start: "npm run worker"}
test: "npm test"
```

## How a merge works

For each item, compare base, A and B:

| Changed by | Result |
| --- | --- |
| Neither | Keep base |
| One fork | Take that fork's version |
| Both, the same way | Apply once |
| Both, differently | Conflict |

1. **Check ancestry.** Both forks must share a base. Unrelated machines are refused.
2. **Check the logs.** Compare each fork with its history. Untracked changes stop the merge until they are committed or ignored.
3. **Plan.** List every change and conflict. `--dry-run` stops here.
4. **Resolve.** A person or an agent decides each conflict.
5. **Apply.** Start a new fork of base, apply the changes, run migrations and restart affected services.
6. **Verify.** Run the tests from base, A and B.
7. **Checkpoint.** If everything passes, capture the result. If not, keep it for inspection and leave base and both forks untouched.

A clean merge can still be broken, for example when A renames a function that B's new code calls. Step 6 is there to catch that.

## Demo

1. Start a small web app with Postgres and capture `base`.
2. Agent A adds a column with a migration and the code that uses it.
3. Agent B installs a library and adds a background worker.
4. Merge both into a new fork of `base`.
5. Show the history, the merge plan, the tests passing and both features running together.
6. Repeat with two edits to the same row, to show a conflict.

## Requirements

- A Linux server (`x86-64` or `arm64`) with KVM and kernel 6.17 or later
- [Virtax on one server](https://docs.virtax.dev/setup/install/one-server.md), with permission to edit `cluster.toml`
- An `oci` application image with Git and Postgres
- Every merged table needs a primary key
- Postgres with `wal_level=logical`, and `REPLICA IDENTITY FULL` on tables whose old values must be kept

## Setup

The full clean-server install script is still being written (`platform/scripts/install-server.sh`).
Current development workflow on the test cluster:

- Go 1.26+; run `go test ./...` from the repo root.
- Virtax Go bindings are generated from the vendored 0.1.22 protos:
  `sh platform/scripts/gen-proto.sh` (needs `protoc`, `protoc-gen-go`,
  `protoc-gen-go-grpc`; see the script header).
- Run the CLI against a reachable Virtax control API:
  `VIRTAX_API=<host[:port]> VIRTAX_API_KEY=<operator-key> go run ./platform/cmd/eden --help`.
- Register `virtax-sessiond` with `[[cluster.guest_services]]` (image, command
  `["/bin/virtax-sessiond"]`, hooks `["before-capture","after-start-from-point","after-wake"]`,
  `keeps = "/var/lib/eden"`) and give machines
  `--service virtax-sessiond --config 'virtax-sessiond={"manifest":"/app/eden.yaml","history":"http://169.254.169.254","stateDir":"/var/lib/eden"}'`.
- The current test cluster uses a temporary mock `eden-history` host service at
  `169.254.169.254:80` and `ttl.sh` images with a 24h TTL; both are placeholders
  to replace with the real history service and durable images.

## Limitations

- One application stack: files, Git, Postgres and declared services
- One worker
- Services restart during a merge, so in-memory sessions are lost
- Two forks inserting rows can receive the same generated ID. The first version reports this as a conflict.
- Side effects outside the machine, such as sent emails or external API writes, cannot be merged or undone
- Secrets must stay out of tracked paths, because tracked content is stored in history
- Until the history backend lands, the platform runs against a temporary mock history host service
- Services are captured from `eden.yaml` changes; live process/port observation and restart detection are in progress
- Guest-service images in test builds use `ttl.sh` (24h TTL) and must be pinned or rebuilt for submission

## Roadmap

| Item | Priority | Status |
| --- | --- | --- |
| Fork hook reaches the history service | Must | In progress — guest hooks proven on Virtax 0.1.22; real history host pending |
| Lineage and checkpoints | Must | In progress — `sessiond` records lineage/checkpoints and uploads via HTTP; history backend pending |
| File and package diffs | Must | In progress — capture + fixtures done; merge engine pending |
| Database row and migration diffs | Must | In progress — migrations captured; row decoding/merge pending |
| Merge dry run, apply and verify | Must | In progress — CLI dry-run + proxies done; `sessiond.Apply`/`RunTests` done; CLI merge apply pending G12 |
| `log` and `diff` in the CLI | Must | In progress — `status/commit/checkpoint/fork/log` live; real diff depends on history |
| Web view of branches and conflicts | Nice | Not started |
| `blame`, `cherry-pick`, `revert` | Later | Not started |
| Multiple workers, combining unrelated machines | Later | Not started |

## Built during the hackathon

Built for the [virtax holiday hackathon](https://virtax.dev/hackathon/) (21 December 2026 to 2 January 2027). This section will list what was built during the event and any earlier or third-party code used.
