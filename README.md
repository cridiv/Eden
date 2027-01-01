# Eden - Git for Virtual Machines

Fork a running [Virtax](https://virtax.dev/) virtual machine, let people or AI agents work in parallel on separate live copies, then inspect what changed, merge everything back together, and verify the result automatically.

> **Status:** Working end to end on **Virtax 0.1.22**. Full 4-VM parallel merge (`base` → `agent-a` + `agent-b` → `main` with zero `--ignore-untracked`), automatic `git merge-file`, zero-code-change Postgres 15 logical decoding + transactional migration/row apply, background service startup, test verification, and live same-row conflict detection + `--resolve` are all implemented and verified on a live cluster.

<!-- Add final demo video URL before submission -->
<!-- **Demo video:** <link> -->

---

## Why Eden

Virtax lets you fork a running machine in milliseconds so multiple engineers or AI coding agents can start from the exact same live state. Once they finish, their work sits in separate running machines.

**Git only merges source code.** It has no idea that one fork added a Postgres column with a migration, another installed an npm package, inserted a new customer order row, and started a background email worker.

**Eden** tracks files, packages, database schema, live Postgres rows, and declared services—then plans and applies a clean three-way merge onto a fresh copy of `base`, runs tests, and refuses to overwrite conflicting changes silently.

### What this unlocks

- **Parallel AI coding agents:** Spin up multiple agents on the same live app + database, let each build a complete feature, and merge all their work cleanly into `main`.
- **Safe schema & feature merges:** Test a database migration in one live fork while teammates ship features in another, then apply both together in one atomic transaction.
- **Live incident debugging:** Fork a running bug without touching production, test fixes side by side, inspect the exact machine diff, and merge the verified patch.
- **Full-stack pull requests:** Review, diff, resolve conflicts, and merge an entire running machine—not just source files.

---

## How it looks

`eden` uses familiar Git-style commands (`status`, `commit`, `log`, `diff`, `merge`) paired with machine nouns (`checkpoint`, `fork`):

```bash
eden checkpoint web -m "base"                    # capture a Virtax point + Eden history entry
eden fork cp_666848e805308dc9 agent-a --machine web
eden fork cp_666848e805308dc9 agent-b --machine web

# agent-a adds a Postgres migration (004_retry.sql) + edits src/checkout.js
eden commit agent-a -m "add retry count"

# agent-b edits the same src/checkout.js + inserts Postgres order #10 (bob) + adds worker service
eden commit agent-b -m "add email worker and bob order"

eden diff agent-a agent-b --machine agent-a
eden merge agent-a agent-b --into main --dry-run
eden merge agent-a agent-b --into main
eden log main --oneline
```

### Verified live output (Virtax 0.1.22)

**1. Dry-run merge plan (both agents edited `src/checkout.js`, plus schema, row, and service changes):**

```text
base checkpoint cp_666848e805308dc9
actions: 5
	write_file     eden.yaml
	write_file     src/checkout.js
	run_migration  migrations/004_retry.sql
	apply_row      orders
	add_service    worker
conflicts: none
migrations in order:
	migrations/004_retry.sql
services to restart:
	worker
```

**2. Verified result inside the fresh merged `main` machine:**

```text
 id | customer | total_cents |  status  | retry_count
----+----------+-------------+----------+-------------
  1 | alice    |        4200 | notified |           0
 10 | bob      |        2500 | notified |           0
(2 rows)

[worker] notified order 1 for alice
[worker] notified order 10 for bob
```

**3. Live same-row Postgres conflict (`conf-a` marks order `#1` `paid`; `conf-b` marks it `cancelled`):**

```bash
$ eden merge conf-a conf-b --into conf-merged --dry-run
base checkpoint cp_666848e805308dc9
actions: 0
conflicts:
	conflict:row_update:orders:{"id":1}  row_update  orders:{"id":1}

$ eden merge conf-a conf-b --into conf-merged --resolve 'conflict:row_update:orders:{"id":1}=a'
merged conf-a and conf-b into conf-merged (mch_6d7bb296d3a03f7cbe96)
```

---

## Concepts

| Term | Meaning |
| --- | --- |
| **Base** | The nearest shared checkpoint both forks started from |
| **Commit** | One recorded step: who, why, what changed, and test status |
| **Checkpoint** | A commit paired with a Virtax point (`cp_...` ↔ `pnt_...`) |
| **Untracked** | Real uncommitted changes on a VM — blocks merges unless committed or `--ignore-untracked` is passed |
| **Conflict** | Both forks changed the same file lines, package version, migration, service port, or database row differently |

**Core rule:** Merges always apply **recorded changes**—they never blindly replay shell commands, because replaying a command can produce a different result.

---

## What gets tracked & merged

| Layer | How changes are captured | How Eden merges them |
| --- | --- | --- |
| **Code** | Git worktree inside tracked paths | Automatic three-way line merge via `git merge-file` (conflict markers if overlapping) |
| **Other files** | SHA-256 content hashes stored in `eden-history` | Take the side that changed; both changed differently is a conflict |
| **Packages** | Deterministic npm `package-lock.json` / `npm-shrinkwrap.json` parsing | Union of additions/removals; conflicting versions report a conflict |
| **Database schema** | SQL files under `migrations/*.sql` | Ordered deterministically and executed first on the merged VM; colliding prefixes conflict |
| **Database rows** | Postgres [logical decoding](https://www.postgresql.org/docs/current/logicaldecoding.html) (`test_decoding`) — zero app code changes | Compared by primary key (`INSERT`/`UPDATE`/`DELETE`), applied atomically after migrations; same-row edits (`row_update`), delete-vs-update (`row_delete_update`), and duplicate generated IDs (`row_pk_collision`) report conflicts |
| **Services** | Declared services in `eden.yaml` managed as process groups | Union of added/updated/removed services; duplicate ports conflict |

**Not tracked:** process memory, open TCP sockets, caches, logs, temp files, and machine identity.

### The manifest (`eden.yaml`)

Each tracked machine declares what matters in `eden.yaml`. Anything outside it is left alone.

```yaml
files:
  - /app
database:
  postgres: {url_env: DATABASE_URL}
services:
  - {name: api, start: "npm start", port: 8000}
  - {name: worker, start: "npm run worker"}
test: "npm test"
```

---

## How a merge works

For every tracked item, Eden compares **base**, **A**, and **B**:

| Changed by | Result |
| --- | --- |
| Neither | Keep base |
| One fork | Take that fork's change |
| Both, identically | Apply once |
| Both, differently | Report conflict |

1. **Check ancestry.** Both forks must share a common `base`. Unrelated machines or incomplete checkpoints are refused.
2. **Check for unsaved work.** Compares live VM state against its last checkpoint. Uncommitted changes stop the merge (`UNTRACKED_CHANGES`) unless `--ignore-untracked` is explicitly passed.
3. **Plan.** Flattens multi-commit histories per fork, runs `git merge-file` for text files, checks ports, migrations, and rows, and outputs an ordered `MergePlan`. `--dry-run` stops here.
4. **Resolve.** Pick winners for any conflicts via `--resolve <conflict-id>=a|b|base|custom`.
5. **Apply.** Forks a brand-new machine from `base`, writes merged files/lockfiles, runs migrations and merged rows in a single Postgres transaction (automatic rollback on error), and starts/restarts affected services.
6. **Verify.** Runs the merged manifest's `test` command (`npm test`) inside the new VM.
7. **Checkpoint.** If tests pass, seals a checkpoint on `main`. If anything fails, keeps the failed machine for inspection and leaves `base`, `agent-a`, and `agent-b` untouched.

---

## Architecture

```mermaid
flowchart LR
  CLI["eden CLI"] -->|Virtax Control API + Inside/Call| API["Virtax Control Plane"]
  API --> A["Fork A: App + Postgres + virtax-sessiond"]
  API --> B["Fork B: App + Postgres + virtax-sessiond"]
  A -->|HTTP 169.254.169.254| H["eden-history (Host Service)"]
  B -->|HTTP 169.254.169.254| H
  H -->|WhoIs over worker socket| W["Virtax Worker"]
```

### `virtax-sessiond` (guest service)

A [Virtax guest service](https://docs.virtax.dev/setup/services.md) running inside every tracked `oci` machine, serving both `virtax.init.Guest` (`Configure`, `Hook`) and `eden.sessiond.Sessiond` (`Status`, `Commit`, `Seal`, `Apply`, `RunTests`, `History`, `Diff`, `MergePlan`, `Checkpoint`).

| Virtax hook | What `virtax-sessiond` does |
| --- | --- |
| `before-capture` | Scans tracked paths, stages changed blobs locally, grabs a fast Postgres WAL bookmark (`Boundary()`), writes the baseline + generated `cp_...` ID to disk — zero network I/O, finishing in milliseconds inside Virtax's 5 s budget |
| `after-start-from-point` | Records the inherited checkpoint ID as `parentCheckpointId`, resolves its commit ID from `eden-history`, and opens a fresh isolated Postgres replication slot (`ResetForFork`) so parent and fork never steal each other's WAL changes |
| `after-wake` | Reconnects cleanly |

After Virtax returns the point ID (`pnt_...`), the CLI calls `sessiond.Seal`, which uploads blobs, commit metadata, and captured Postgres rows to `eden-history` and marks the checkpoint complete. If a hook times out, the checkpoint stays incomplete and cannot be merged.

### `eden-history` (`historyd`, host service)

- Runs privately on the Virtax host at **`169.254.169.254`** — reachable by guest VMs even with internet egress disabled.
- **Zero-trust machine identity:** Because a fork inherits an exact copy of its parent's disk, `historyd` never trusts a `machineId` sent in a request body. Every `/v1/` call resolves the caller's live TCP source IP through Virtax's `virtax.cluster.Hosted/WhoIs` gRPC API over `--worker` and rejects spoofed requests with `403 IDENTITY_MISMATCH`.
- **Durable local storage:** SQLite (`WAL` mode + foreign keys) for machines, commits, checkpoints, blob metadata, and events, paired with a SHA-256 content-addressed disk blob store (`blobs/<aa>/<sha256>`) verified on read and write.
- **Three-way merge engine:** Lineage traversal, multi-commit flattening, `git merge-file` text merging, conflict detection/resolution, and transactional Postgres apply helpers.

### History HTTP API

| Route | Request | Response |
| --- | --- | --- |
| `GET /healthz` | — | `200 OK` |
| `POST /v1/blobs` | raw bytes (`application/octet-stream`) | `shared.PutBlobResponse` (`sha256`, `size`) |
| `GET /v1/blobs/{sha256}` | — | raw file bytes |
| `POST /v1/commits` | `shared.CreateCommitRequest` | `201 Created` |
| `GET /v1/commits?machineId=` | — | `{"commits":[shared.Commit,...]}` |
| `POST /v1/checkpoints` | `shared.CreateCheckpointRequest` | `201 Created` |
| `GET /v1/checkpoints/{id}` | — | `shared.Checkpoint` |
| `POST /v1/lineage` / `GET /v1/lineage/{machineId}` | `shared.LineageRequest` / — | `shared.LineageResponse` |
| `POST /v1/diff` | `shared.DiffRequest` | `shared.DiffResponse` |
| `POST /v1/merge/plan` | `shared.MergePlanRequest` | `shared.MergePlan` |

---

## Measured performance

Measured across real TCP connections, SQLite WAL storage, `git merge-file`, real Postgres 15/16 (`wal_level=logical`), and live Virtax 0.1.22 / cloud VMs:

| Operation | Measured time | Context |
| --- | --- | --- |
| `before-capture` Postgres WAL bookmark (`pgcapture.Boundary`) | **0.34 ms** *(Docker)* · **0.42 ms** *(cloud VM)* | 99.99% headroom inside Virtax's 5,000 ms hook limit |
| Full 3-way merge plan + `git merge-file` (`POST /v1/merge/plan`) | **2.39 ms** *(local)* · **17.16 ms** *(cross-VM)* | Instant `--dry-run` planning |
| Decode live Postgres WAL row changes (`pgcapture.Since`) | **1.59 – 2.53 ms** | Zero app code changes required |
| Reject spoofed caller via `whoIs` (`403 IDENTITY_MISMATCH`) | **3.33 ms** *(local)* · **9.29 ms** *(cross-VM)* | Enforced on every `/v1/` call |
| Apply migration + merged rows in 1 Postgres transaction | **7.89 ms** *(Docker)* · **13.88 ms** *(cloud VM)* | Full atomic rollback on constraint error (`9.88 ms`) |
| `eden-history` (`historyd`) resident memory | **~16 MB RAM** | Single static Go binary + SQLite |

---

## Repository layout

One Go 1.26 module at the repository root (`module github.com/cridiv/Eden`):

```text
Eden/
├── go.mod                                  # module github.com/cridiv/Eden (Go 1.26)
├── install.sh                              # One-line binary installer (GitHub Releases + SHA-256)
├── .github/workflows/release.yml           # Tag-triggered CLI release & ghcr.io image publisher
├── README.md
├── shared/                                 # Shared contracts between history & platform
│   ├── types.go                            # Commit, Checkpoint, ChangeSet, MergePlan, Conflict, ...
│   ├── rpc.go                              # History HTTP + sessiond call contracts & error codes
│   ├── manifest.go                         # eden.yaml parser & validator
│   └── fixtures/                           # base, fork-a, fork-b, conflict JSON fixtures
├── history/                                # History host service, merge engine & Postgres capture
│   ├── cmd/historyd/main.go                # Virtax host-service entrypoint (--listen, --config, --worker)
│   ├── Dockerfile                          # Static /bin/historyd + git container image
│   ├── db.go                               # SQLite WAL store (machines, commits, checkpoints, blobs, events)
│   ├── blobs.go                            # SHA-256 content-addressed disk blob store
│   ├── whois.go                            # Zero-trust caller IP -> machineId verification
│   ├── whois_virtax.go                     # Virtax 0.1.22 virtax.cluster.Hosted/WhoIs gRPC client
│   ├── lineage.go                          # Common-base ancestry & latest complete checkpoint resolution
│   ├── merge_text.go                       # Three-way text merging via git merge-file
│   ├── diff.go                             # Multi-commit flattening & three-way diff engine
│   ├── planner.go                          # Merge planner, untracked gate & conflict resolution
│   ├── db_merge.go                         # Deterministic migration ordering & single-tx Postgres apply
│   ├── server.go                           # HTTP API routes & identity middleware
│   └── pgcapture/                          # Exportable Postgres logical decoding capture package
│       ├── capture.go                      # Start, Boundary, Since, Advance, ResetForFork, Close
│       └── parser.go                       # Postgres test_decoding WAL line parser
└── platform/                               # Virtax integration, guest daemon & CLI
    ├── cmd/eden/main.go                    # eden CLI entrypoint
    ├── cmd/virtax-sessiond/main.go         # Guest service entrypoint
    ├── internal/
    │   ├── cli/                            # checkpoint, fork, commit, status, log, diff, merge
    │   ├── virtax/                         # Virtax 0.1.22 gRPC client & generated bindings
    │   ├── capture/                        # File, deterministic npm lockfile, migration & service capture
    │   ├── sessiond/                       # Guest gRPC server, hooks, pgcapture wiring, Apply, RunTests
    │   └── hooks/                          # Virtax lifecycle hook scaffold
    ├── proto/                              # Vendored Virtax 0.1.22 protos & eden/sessiond.proto
    ├── examples/demo-app/                  # Runnable Node + Postgres demo app & fork-changes
    ├── deploy/cluster.toml.example         # Virtax 0.1.22 single-node cluster config
    ├── image/Containerfile                 # virtax-sessiond guest-service image
    └── scripts/                            # build.sh, gen-proto.sh (install-server.sh & demo.sh scaffolds)
```

---

## Requirements & Setup

### Prerequisites
- Linux host (`x86_64` or `arm64`) with `/dev/kvm` and kernel **6.17+**
- [Virtax 0.1.22](https://docs.virtax.dev/setup/install/one-server.md) single-node cluster with access to edit `cluster.toml`
- Go **1.26+** (to build the CLI and run tests locally)
- An `oci` application image containing Git and Postgres (`wal_level=logical`, primary keys on merged tables, and `REPLICA IDENTITY FULL` on tables where old row values must be tracked)

### Install the `eden` CLI

**1. With Go (primary method):**

```bash
go install github.com/cridiv/Eden/platform/cmd/eden@latest
eden version
```

**2. Prebuilt binary (no Go required — macOS & Linux):**

```bash
curl -fsSL https://raw.githubusercontent.com/cridiv/Eden/main/install.sh | sh
eden version
```

*(Downloads the matching `darwin`/`linux` release binary from GitHub Releases and verifies its SHA-256 checksum automatically.)*

### Build & run unit tests locally

```bash
go build ./...
go test -race ./...
```

### Build & deploy services on Virtax 0.1.22

1. **Use the published `ghcr.io` images** (or build and push to your own registry):

   ```bash
   # Published automatically on every v* release tag:
   #   ghcr.io/cridiv/eden-history:latest
   #   ghcr.io/cridiv/eden-sessiond:latest

   # Or build manually:
   docker build --platform linux/amd64 -f history/Dockerfile -t ghcr.io/cridiv/eden-history:v0.1.0 .
   docker push ghcr.io/cridiv/eden-history:v0.1.0

   GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build \
     -o platform/.virtax/bin/virtax-sessiond ./platform/cmd/virtax-sessiond
   docker build --platform linux/amd64 -f platform/image/Containerfile platform/.virtax/bin -t ghcr.io/cridiv/eden-sessiond:v0.1.0
   docker push ghcr.io/cridiv/eden-sessiond:v0.1.0
   ```

2. **Register both services in `cluster.toml`** (see [`platform/deploy/cluster.toml.example`](platform/deploy/cluster.toml.example)):

   ```toml
   [[cluster.guest_services]]
   name = "virtax-sessiond"
   image = "ghcr.io/cridiv/eden-sessiond:latest"
   command = ["/bin/virtax-sessiond"]
   hooks = ["before-capture", "after-start-from-point", "after-wake"]
   keeps = "/var/lib/eden"

   [[cluster.host_services]]
   name = "eden-history"
   at = "169.254.169.254"
   image = "ghcr.io/cridiv/eden-history:latest"
   command = ["/bin/historyd"]
   config = { dataDir = "/var/lib/virtax/services/host/eden-history/data" }
   ```

   Apply with `virtax-install up cluster.toml`. *(Keep `dataDir` outside the service `files/` directory so history persists across image updates.)*

3. **Start a tracked machine** with `virtax-sessiond` attached (pass machine env vars inside `env` because Virtax launches guest services with a clean environment):

   ```bash
   --service virtax-sessiond \
   --config 'virtax-sessiond={"manifest":"/app/eden.yaml","history":"http://169.254.169.254","stateDir":"/var/lib/eden","env":{"DATABASE_URL":"postgres://postgres:postgres@127.0.0.1:5432/eden?sslmode=disable"}}'
   ```

4. **Run the `eden` CLI** against your Virtax control API:

   ```bash
   export VIRTAX_API=<cluster-host>
   export VIRTAX_API_KEY=<operator-key>
   eden status web
   ```

*(Note: `platform/scripts/install-server.sh` and `platform/scripts/demo.sh` are currently placeholder scaffolds; use `platform/deploy/cluster.toml.example` and the steps above for cluster deployment.)*

---

## Limitations

- **Single worker & focused stack:** Targets one Virtax worker and one application stack (files, Git, npm packages, Postgres, and services declared in `eden.yaml`).
- **Service restarts on merge:** Services restart when applied to a merged machine, so in-memory process state and open connections are not preserved.
- **Postgres prerequisites:** Merged tables require primary keys, `wal_level=logical`, and `REPLICA IDENTITY FULL` for full old-row tracking.
- **Auto-increment collisions:** Two forks inserting new rows that receive the same generated primary key report as a `row_pk_collision` conflict in v1.
- **External side effects & secrets:** Actions outside the machine (sent emails, third-party API writes) cannot be merged or rolled back, and secrets should stay outside tracked paths because tracked file contents are stored in history.
- **Declared services only:** Service changes are tracked from `eden.yaml` diffs; external ad-hoc processes started outside `eden.yaml` are not captured.

---

## Roadmap

| Item | Priority | Status |
| --- | --- | --- |
| Guest fork hooks & zero-trust `whoIs` identity | Must | **Done** — verified live on Virtax 0.1.22 |
| Durable history ledger, SHA-256 blobs & lineage | Must | **Done** — SQLite WAL + disk blob store verified |
| File, lockfile, package & service diffs + `git merge-file` | Must | **Done** — verified live (deterministic npm lock parsing) |
| Postgres logical decoding row capture & transactional merge | Must | **Done** — verified live on Postgres 15 & 16 |
| `checkpoint`, `fork`, `commit`, `status`, `log`, `diff`, `merge` CLI | Must | **Done** — verified live across 4 side-by-side VMs + conflict `--resolve` |
| Automated one-command `install-server.sh` / `demo.sh` & durable registry tags | Nice | Planned |
| Web UI for branch graph and visual conflict resolution | Nice | Planned |
| `blame`, `cherry-pick`, `revert` | Later | Planned |
| Multi-worker clusters & combining unrelated machines | Later | Planned |

---

## Built during the hackathon

Built from scratch for the **[Virtax Holiday Hackathon](https://virtax.dev/hackathon/)** (21 December 2026 – 2 January 2027) by **James** (Engineer 1 — `shared/`, `history/`, `pgcapture/`, `db_merge.go`) and **Joshua** (Engineer 2 — `platform/` CLI, `virtax-sessiond`, capture, apply, Virtax 0.1.22 integration, and demo app).

### Third-party software & libraries used
- **Virtax 0.1.22** & its vendored gRPC protocol definitions (`platform/proto/virtax/`)
- **Go 1.26** standard library
- **`modernc.org/sqlite`** — pure-Go SQLite driver for `historyd`
- **`github.com/jackc/pgx/v5`** — PostgreSQL driver for logical decoding and transactional apply
- **`google.golang.org/grpc`** & **`google.golang.org/protobuf`** — Virtax Control/Init/Hosted gRPC communication
- **`gopkg.in/yaml.v3`** — `eden.yaml` manifest parsing
- **`git` (`git merge-file`)** — three-way line-level text merging
- **PostgreSQL 15/16 (`test_decoding`)**, **Node.js 20**, **Express**, and **`pg`** — demo application stack
