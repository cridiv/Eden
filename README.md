<div align="center">
<h1>
  <img alt="Eden logo" src="app/public/brand/eden-hex-merge-dark.svg" width="60" align="absmiddle">
  &nbsp;Eden
</h1>

### **Git for Virtual Machines.**

Fork a running [Virtax](https://virtax.dev/) virtual machine in milliseconds, let engineers or AI coding agents change code, packages, Postgres schemas, live database rows, and background services in parallel—then diff, resolve conflicts, and merge everything into a fresh verified VM with **zero application code changes**.

[![Website](https://img.shields.io/badge/Website-eden.boxd.sh-31C776?style=flat-square&labelColor=173F2F)](https://eden.boxd.sh)
[![Eden Version](https://img.shields.io/github/v/release/cridiv/Eden?include_prereleases&label=Eden&color=173F2F&style=flat-square)](https://github.com/cridiv/Eden/releases)
[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-173F2F?style=flat-square&logo=go&logoColor=F5F1E6)](go.mod)
[![Virtax 0.1.22](https://img.shields.io/badge/Virtax-0.1.22-82966A?style=flat-square)](https://virtax.dev/)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Linux-173F2F?style=flat-square)](#quickstart)
[![Verified Live](https://img.shields.io/badge/Verified-4%20Live%20VMs-173F2F?style=flat-square)](#verified-live-on-virtax-0122)
[![Agent Skill](https://img.shields.io/badge/AI%20Agents-SKILL.md%20Included-D4A653?style=flat-square&labelColor=173F2F)](skills/eden/SKILL.md)
[![CI](https://img.shields.io/github/actions/workflow/status/cridiv/Eden/ci.yml?branch=main&label=CI&color=173F2F&style=flat-square)](.github/workflows/ci.yml)
[![Go Report / Release](https://img.shields.io/github/actions/workflow/status/cridiv/Eden/release.yml?label=Release&color=173F2F&style=flat-square)](.github/workflows/release.yml)

[Website](https://eden.boxd.sh) · [Demo Video](#demo-video) · [Hard Problems Solved](#how-eden-uses-virtax--hard-problems-solved) · [Check It Yourself](#check-it-yourself-30-seconds-no-kvm-needed) · [Live Proof](#verified-live-on-virtax-0122) · [Quickstart](#quickstart) · [Deploy](#deploy-on-virtax-0122)

</div>

<a id="demo-video"></a>

<div align="center">

<a href="https://youtu.be/eCOmpodWo2Q">
  <img src="https://img.youtube.com/vi/eCOmpodWo2Q/maxresdefault.jpg" alt="Watch the Eden demo video on YouTube" width="760" />
</a>

<p><sub>▶ <a href="https://youtu.be/eCOmpodWo2Q"><strong>Watch the demo walkthrough on YouTube</strong></a></sub></p>

</div>

---

<div align="center">

|                     **1.39 ms + 0.42 ms**                     |                          **50/50 + 25/25**                          |                **~16 MB RAM**                 |               **0 code changes**               |
| :-----------------------------------------------------------: | :-----------------------------------------------------------------: | :-------------------------------------------: | :--------------------------------------------: |
| Full `before-capture` hook p50 (`1.39 ms`) + WAL bookmark (`0.42 ms`) | Repeated merge, conflict & mid-merge `SIGKILL` crash soak trials in CI | Private `eden-history` host service footprint | Live Postgres row capture via logical decoding |

</div>

---

## How Eden Uses Virtax & Hard Problems Solved

```mermaid
flowchart LR
  CLI["eden CLI"] -->|Virtax Control API + Inside/Call| API["Virtax Control Plane"]
  API --> A["Fork A: App + Postgres + virtax-sessiond"]
  API --> B["Fork B: App + Postgres + virtax-sessiond"]
  A -->|HTTP 169.254.169.254| H["eden-history (Host Service)"]
  B -->|HTTP 169.254.169.254| H
  H -->|Hosted.WhoIs over worker socket| W["Virtax Worker"]
```

1. **Full `before-capture` hook well inside Virtax's 5,000 ms budget (zero network I/O):** During `before-capture`, `virtax-sessiond` parses `eden.yaml`, walks tracked paths, hashes files (SHA-256), parses npm lockfiles, detects migrations, stages changed blobs locally, grabs a Postgres WAL bookmark (`pgcapture.Boundary()`, `0.34–0.42 ms`), and persists the checkpoint baseline to disk—with zero network I/O. Across 50 consecutive full-hook runs on the demo app tree, the complete hook takes **`1.39 ms` p50 / `2.90 ms` p95 / `4.39 ms` max** (`4.03 ms` p50 under `-race`), leaving >99.9% headroom. Once Virtax returns the point ID (`pnt_...`), `sessiond.Seal` uploads blobs, commits, and captured rows asynchronously.
2. **Zero-trust machine identity after disk-cloned forks:** Because a forked VM starts with a byte-for-byte copy of its parent's disk (including `/var/lib/eden`), `eden-history` **never trusts a `machineId` sent in a request body**. Every `/v1/` call resolves the caller's live TCP source IP against Virtax's `virtax.cluster.Hosted/WhoIs` gRPC API over `--worker` and rejects spoofed requests with `403 IDENTITY_MISMATCH`.
3. **Zero-code-change Postgres capture & per-fork replication-slot isolation:** `history/pgcapture` consumes Postgres `test_decoding` WAL streams without application code changes or SQL triggers. On Virtax's `after-start-from-point` hook, each fork calls `ResetForFork` to allocate its own isolated replication slot so parent and sibling forks never steal each other's WAL entries.
4. **Offline-first private host service with crash-durable storage:** `eden-history` (`historyd`, ~16 MB RAM) listens privately at **`169.254.169.254`** so locked-down VMs with internet egress disabled still work. History is stored in SQLite (`WAL` mode + foreign keys) paired with a SHA-256 content-addressed blob store verified on read and write—proven across repeated `SIGKILL` crashes mid-merge with zero lost commits or blobs.
5. **Atomic single-transaction DDL + DML merge apply:** `history/db_merge.go` orders migrations deterministically, builds strictly parameterized SQL (`INSERT`/`UPDATE`/`DELETE`) with zero string interpolation, and applies migrations + merged rows inside one Postgres transaction—rolling back both DDL and rows completely if any constraint fails, while keeping `base`, `agent-a`, and `agent-b` untouched.

> **Why Virtax 0.1.22:** Eden was built, vendored (`platform/proto/virtax/`), and verified on **Virtax 0.1.22**, the stable release running on our Boxd host kernel (`6.18.0-boxd7`). We stayed on 0.1.22 rather than performing a one-way rules-16 upgrade to 0.1.29/0.1.30 on Boxd; both services target Virtax's standard guest/host service hooks, `Inside/Call`, and `Hosted.WhoIs` interfaces.

---

## Why Eden

[Virtax](https://virtax.dev/) already solves half the problem: it forks a running virtual machine in milliseconds, cloning the app, packages, services, and live Postgres database so multiple engineers or AI agents can work side by side from the exact same live state.

**Then everyone finishes—and their work lives inside separate running machines.**

Git only understands source files. It cannot see that `agent-a` added a Postgres column via a migration while `agent-b` edited the same file, installed an npm package, inserted a new customer order into Postgres, and started a background email worker.

**Eden closes the loop.** It brings Git's full branching, diffing, conflict-detection, and three-way merge model to the entire running VM:

| Capability                                                |   Git   | Virtax alone | **Eden** |
| --------------------------------------------------------- | :-----: | :----------: | :------: |
| Source code three-way line merge (`git merge-file`)       |   Yes   |      No      | **Yes**  |
| Instant live VM forking (app + DB + services)             |   No    |     Yes      | **Yes**  |
| npm packages & lockfile merging                           | Partial |      No      | **Yes**  |
| Postgres schema migrations ordered & applied              |   No    |      No      | **Yes**  |
| Live Postgres row capture & primary-key three-way merge   |   No    |      No      | **Yes**  |
| Declared background services merged & restarted           |   No    |      No      | **Yes**  |
| Same-row conflict detection & `--resolve`                 |   No    |      No      | **Yes**  |
| Atomic rollback & automatic test verification before seal |   No    |      No      | **Yes**  |

### What this unlocks

- **Parallel AI coding agents:** Spin up multiple agents on live copies of the same running app + database, let each build and test a full-stack feature independently, and merge all their work cleanly into `main`.
- **Safe schema & feature merges:** Evolve Postgres schema in one live fork while another fork writes application features and live rows—Eden applies migrations first and merged rows second inside a single atomic transaction.
- **Live incident debugging:** Fork a failing production-like VM without touching live traffic, test candidate fixes in parallel, inspect the exact full-machine diff, and merge the verified patch.
- **Full-stack pull requests:** Review, diff, resolve conflicts, and merge an entire running machine—not just text files.

---

## Quickstart

### 1. Install the `eden` CLI

**With Go (recommended — Go 1.26+):**

```bash
go install github.com/cridiv/Eden/platform/cmd/eden@v0.1.0
eden version
```

**Prebuilt binary (macOS & Linux — no Go required):**

```bash
curl -fsSL https://raw.githubusercontent.com/cridiv/Eden/main/install.sh | sh
eden version
```

_Downloads the matching `darwin`/`linux` (`arm64`/`amd64`) release archive from GitHub Releases and verifies its SHA-256 checksum automatically._

### 2. Point `eden` at your Virtax cluster

```bash
export VIRTAX_API=<cluster-host>
export VIRTAX_API_KEY=<operator-key>
eden status web
```

### 3. Use Eden with AI Coding Agents

Eden ships a ready-to-use portable Agent Skill at [`skills/eden/SKILL.md`](skills/eden/SKILL.md). Any agent that can run shell commands (Claude Code, Codex, Cursor, Antigravity, Gemini CLI) learns the exact `eden` CLI commands plus strict merge-safety guardrails (always `--dry-run` first, never guess conflict winners, never pass `--ignore-untracked` silently, always merge into a fresh target VM).

```bash
# Install directly via skills.sh (or copy skills/eden/ into .agents/skills/eden/ or .claude/skills/eden/)
npx skills add cridiv/Eden
```

Once installed, prompt your agent naturally:

> _"Checkpoint `web` as `base`, fork `agent-a` and `agent-b`, let them finish their tasks, preview `eden merge agent-a agent-b --into main --dry-run`, and ask me before resolving any conflicts."_

---

## Verified Live on Virtax 0.1.22

Every command and output below comes directly from our live 4-VM Virtax 0.1.22 run (raw transcript: [`results/demo-transcript.txt`](results/demo-transcript.txt)) with **zero `--ignore-untracked` flags** and **zero faked output**.

### The workflow

```bash
# 1. Capture a shared base checkpoint on the live checkout store VM
eden checkpoint web -m "base"

# 2. Fork two live machines from base (each gets code + Postgres + services in milliseconds)
eden fork cp_666848e805308dc9 agent-a --machine web
eden fork cp_666848e805308dc9 agent-b --machine web

# 3. Agent A adds Postgres migration 004_retry.sql + payment retry logic in src/checkout.js
eden commit agent-a -m "add retry count"

# 4. Agent B edits the SAME src/checkout.js + inserts Postgres order #10 (bob) + adds worker service
eden commit agent-b -m "add email worker and bob order"

# 5. Inspect the cross-VM diff and preview the full merge plan
eden diff agent-a agent-b --machine agent-a
eden merge agent-a agent-b --into main --dry-run

# 6. Merge both forks into a brand-new verified VM
eden merge agent-a agent-b --into main
eden log main --oneline
```

### Real output 1 — Dry-run merge plan (code + schema + live row + service)

Both agents edited `src/checkout.js` simultaneously. Eden automatically three-way merges the file with `git merge-file`, schedules Agent A's SQL migration ahead of Agent B's Postgres row insert, and queues Agent B's new `worker` service:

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

### Real output 2 — Verified inside the fresh `main` VM

Eden forked a fresh `main` (`mch_0cc8bd82e129afe55cdf`) from `base`, applied all 5 actions, ran `npm test`, and sealed checkpoint `cp_7d5648599d8e1443`. Inspecting live Postgres, checkout code, and worker logs inside `main`:

```text
 id | customer | total_cents |  status  | retry_count
----+----------+-------------+----------+-------------
  1 | alice    |        4200 | notified |           0
 10 | bob      |        2500 | notified |           0
(2 rows)

{ total: 12.5, currency: 'USD', retries: 2 } USD 12.50

[worker] notified order 1 for alice
[worker] notified order 10 for bob
```

- Agent A's `retry_count` column and `retries: 2` checkout logic are live.
- Agent B's `USD 12.50` formatter, Bob's `$25` order (`#10`), and background `worker` service are live—and the worker already processed both Alice's and Bob's orders.
- `web`, `agent-a`, and `agent-b` remain completely untouched.

### Real output 3 — Live same-row Postgres conflict + resolution

When `conf-a` updates order `#1` to `paid` and `conf-b` updates the same row to `cancelled`, Eden refuses to silently overwrite either side:

```bash
$ eden merge conf-a conf-b --into conf-merged --dry-run
base checkpoint cp_666848e805308dc9
actions: 0
conflicts:
	conflict:row_update:orders:{"id":1}  row_update  orders:{"id":1}

$ eden merge conf-a conf-b --into conf-merged --resolve 'conflict:row_update:orders:{"id":1}=a'
base checkpoint cp_666848e805308dc9
actions: 1
	apply_row  orders
conflicts: none
forked conf-merged as mch_6d7bb296d3a03f7cbe96
merged conf-a and conf-b into conf-merged (mch_6d7bb296d3a03f7cbe96)
```

---

## Measured Performance

Measured across real TCP sockets, SQLite WAL storage, `git merge-file`, Postgres 15/16 (`wal_level=logical`), and live Virtax 0.1.22 / cloud VMs—zero mocked benchmarks:

| Operation                                                          | Measured latency / pass count                       | Why it matters                                        |
| ------------------------------------------------------------------ | --------------------------------------------------- | ----------------------------------------------------- |
| Full `before-capture` hook (file walk + SHA-256 + lockfile + staging, 50 runs) | **1.39 ms** p50 · **2.90 ms** p95 · **4.39 ms** max *(4.03 ms p50 under `-race`)* | Complete hook stays <0.1% of Virtax's 5,000 ms budget |
| `before-capture` Postgres WAL bookmark (`pgcapture.Boundary`)      | **0.34 ms** _(Docker)_ · **0.42 ms** _(cloud VM)_   | Added to the file hook above (~1.8 ms total median)   |
| Full 3-way merge plan + `git merge-file` (`POST /v1/merge/plan`)   | **2.39 ms** _(local)_ · **17.16 ms** _(cross-VM)_   | Instant `--dry-run` planning before touching any VM   |
| Decode live Postgres WAL row changes (`pgcapture.Since`)           | **1.59 – 2.53 ms**                                  | Zero app code changes, zero SQL triggers              |
| Reject spoofed caller via Virtax `WhoIs` (`403 IDENTITY_MISMATCH`) | **3.33 ms** _(local)_ · **9.29 ms** _(cross-VM)_    | Zero-trust identity enforced on every `/v1/` request  |
| Single-tx migration + merged row apply (`ApplyDBMergePostgres`)    | **7.89 ms** _(Docker)_ · **13.88 ms** _(cloud VM)_  | Full atomic rollback on constraint errors (`9.88 ms`) |
| Repeated merge, conflict & crash soak (`tests/history/soak_test.go`) | **50/50 passed** *(20 clean, 15 conflicts, 8 double server crashes, 7 atomic rollbacks)* | Runs on every push in GitHub Actions under `-race`    |
| Live 4-Postgres 16 + `SIGKILL` crash soak (`tests/docker/run.sh`)  | **25/25 passed** *(hard `docker kill -s KILL historyd` mid-soak)* | Runs on every push in GitHub Actions with real Postgres 16 |
| `eden-history` (`historyd`) resident memory                        | **~16 MB RAM**                                      | Single static Go binary + embedded SQLite             |

---

## Check It Yourself (30 seconds, no KVM needed)

Every push to `main` automatically runs both suites below in [`.github/workflows/ci.yml`](.github/workflows/ci.yml). You can also run them locally on any macOS or Linux machine—no KVM server required:

### 1. Run the full Go test suite with the race detector (~10 seconds)

```bash
go test -v -race ./...
```

Includes the 50-run full `before-capture` hook benchmark (`TestBeforeCaptureFullHookTiming`), the **50-trial repeated merge, conflict & mid-merge server crash soak** (`tests/history/soak_test.go`), SQLite WAL ledger, SHA-256 blob tamper checks, Virtax `Hosted.WhoIs` gRPC spoofing rejection (`403 IDENTITY_MISMATCH`), `git merge-file`, all 7 conflict kinds, 10-VM concurrent write stress testing (`tests/history/e2e_matrix_test.go`), Postgres `test_decoding` WAL parsing (`tests/pgcapture/`), atomic DB rollback, `virtax-sessiond` lifecycle hooks, and CLI flows.

### 2. Run the live 4-Postgres 16 integration & `SIGKILL` crash lab (~30 seconds, Docker only)

```bash
./tests/docker/run.sh
```

Spins up real `historyd` + four real **Postgres 16 (`wal_level=logical`)** containers on an isolated Docker network and verifies all 7 live end-to-end scenarios with real per-operation millisecond timings:
1. Real TCP source-IP `whoIs` spoofing (`403`) & unmapped IP (`401`) rejection
2. Live Postgres logical decoding capture + `ResetForFork` replication-slot isolation
3. `historyd` container restart durability
4. Automatic `git merge-file` + single-transaction DDL migration & row merge (`ApplyDBMergePostgres`)
5. Live Postgres `row_update` & `row_pk_collision` conflict detection and `--resolve`
6. Atomic DDL + DML rollback on Postgres `NOT NULL` constraint violation
7. **25-trial repeated Postgres 16 merge, conflict & rollback soak with a live `docker kill -s KILL historyd` mid-soak crash and recovery**

### 3. Inspect raw Virtax 0.1.22 proof output

- Unedited 4-VM live Virtax 0.1.22 cluster transcript: [`results/demo-transcript.txt`](results/demo-transcript.txt)

---

## How It Works

### Three-way merge semantics

For every tracked item, Eden compares **base**, **A**, and **B**:

| Changed by        | Result                                                                                                                             |
| ----------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| Neither           | Keep `base`                                                                                                                        |
| One fork          | Apply that fork's change                                                                                                           |
| Both, identically | Apply once                                                                                                                         |
| Both, differently | Report structured conflict (`file`, `package`, `migration`, `service_port`, `row_update`, `row_delete_update`, `row_pk_collision`) |

**Core invariant:** Eden always applies **recorded state changes**—it never blindly replays shell commands, because replaying a command can fetch different packages, generate different IDs, or hit external side effects.

### The 7-step merge pipeline

1. **Ancestry check** — Walks fork lineage in `eden-history` to find the nearest shared complete `base` checkpoint. Unrelated VMs (`UNRELATED_MACHINES`) or incomplete snapshots (`INCOMPLETE_CHECKPOINT`) are refused.
2. **Unsaved-work gate** — Compares each fork's live state against its last checkpoint. Uncommitted changes stop the merge (`UNTRACKED_CHANGES`) unless `--ignore-untracked` is explicitly passed.
3. **Plan** — Flattens multi-commit histories per fork, merges text files with `git merge-file`, checks packages, service ports, migrations, and Postgres rows, and emits an ordered `MergePlan`. `--dry-run` stops here.
4. **Resolve** — Accept explicit per-conflict choices via `--resolve '<conflict-id>=a|b|base'`.
5. **Apply on a fresh VM** — Forks a brand-new machine from `base`, writes merged files/lockfiles, runs ordered SQL migrations and merged Postgres rows in **one atomic transaction** (rolling back completely on error), and starts/restarts affected services.
6. **Verify** — Runs the merged manifest's `test` command inside the new VM.
7. **Seal or preserve** — If tests pass, seals a new checkpoint on the target VM. If anything fails, keeps the failed machine alive for inspection and leaves `base`, `agent-a`, and `agent-b` untouched.

### What gets tracked & merged

| Layer               | Capture mechanism                                                                                           | Merge strategy                                                                                                                                               |
| ------------------- | ----------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **Source code**     | Git worktree inside tracked paths                                                                           | Three-way line merge via `git merge-file`                                                                                                                    |
| **Other files**     | SHA-256 content hashes in `eden-history`                                                                    | Take changed side; divergent edits report `file` conflict                                                                                                    |
| **Packages**        | Depth-sorted deterministic `package-lock.json` / `npm-shrinkwrap.json` parsing                              | Union of additions/removals; divergent versions report `package` conflict                                                                                    |
| **Database schema** | SQL files under `migrations/*.sql`                                                                          | Numeric-prefix deterministic ordering; colliding prefixes report `migration` conflict                                                                        |
| **Database rows**   | Postgres [logical decoding](https://www.postgresql.org/docs/current/logicaldecoding.html) (`test_decoding`) | Compared by primary key (`INSERT`/`UPDATE`/`DELETE`), applied atomically after migrations; catches `row_update`, `row_delete_update`, and `row_pk_collision` |
| **Services**        | Declared services in `eden.yaml` managed as process groups                                                  | Union of added/updated/removed services; duplicate ports report `service_port` conflict                                                                      |

**Explicitly excluded:** process memory, open TCP sockets, caches, logs, temp files, and machine identity.

### The manifest (`eden.yaml`)

Each tracked VM declares what matters in `eden.yaml`; everything outside it is untouched:

```yaml
files:
  - /app
database:
  postgres:
    url_env: DATABASE_URL
services:
  - name: api
    start: "npm start"
    port: 8000
  - name: worker
    start: "npm run worker"
test: "npm test"
```

---

## API & Lifecycle Hooks Reference

<details>
<summary><strong>History HTTP API &amp; Virtax lifecycle hooks (click to expand)</strong></summary>

#### `virtax-sessiond` lifecycle hooks

| Virtax hook              | Behavior                                                                                                                                                                  |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `before-capture`         | Scans tracked paths, stages blobs locally, captures Postgres WAL bookmark (`Boundary()`), writes `cp_...` baseline to disk (zero network I/O)                             |
| `after-start-from-point` | Records inherited checkpoint as `parentCheckpointId`, resolves its commit ID from `eden-history`, and creates a fresh isolated Postgres replication slot (`ResetForFork`) |
| `after-wake`             | Reconnects cleanly                                                                                                                                                        |

#### `eden-history` HTTP endpoints (`169.254.169.254`)

| Route                                              | Request                                | Response                                    |
| -------------------------------------------------- | -------------------------------------- | ------------------------------------------- |
| `GET /healthz`                                     | —                                      | `200 OK`                                    |
| `POST /v1/blobs`                                   | raw bytes (`application/octet-stream`) | `shared.PutBlobResponse` (`sha256`, `size`) |
| `GET /v1/blobs/{sha256}`                           | —                                      | raw file bytes                              |
| `POST /v1/commits`                                 | `shared.CreateCommitRequest`           | `201 Created`                               |
| `GET /v1/commits?machineId=`                       | —                                      | `{"commits":[shared.Commit,...]}`           |
| `POST /v1/checkpoints`                             | `shared.CreateCheckpointRequest`       | `201 Created`                               |
| `GET /v1/checkpoints/{id}`                         | —                                      | `shared.Checkpoint`                         |
| `POST /v1/lineage` / `GET /v1/lineage/{machineId}` | `shared.RecordLineageRequest` / —      | `shared.LineageResponse`                    |
| `POST /v1/diff`                                    | `shared.DiffRequest`                   | `shared.DiffResponse`                       |
| `POST /v1/merge/plan`                              | `shared.MergePlanRequest`              | `shared.MergePlan`                          |

</details>

---

## Deploy on Virtax 0.1.22

### Prerequisites

- Linux host (`x86_64` or `arm64`) with `/dev/kvm` and kernel **6.17+**
- [Virtax 0.1.22](https://docs.virtax.dev/setup/install/one-server.md) single-node cluster with access to edit `cluster.toml`
- An `oci` application image containing Git and Postgres (`wal_level=logical`, primary keys on merged tables, and `REPLICA IDENTITY FULL` for full old-row tracking)

### Build & test locally

```bash
go build ./...
go test -race ./...
```

### Register Eden services in `cluster.toml`

Every `v*` release tag automatically publishes container images to GitHub Container Registry (`ghcr.io/cridiv/eden-history:v0.1.0` / `:latest` and `ghcr.io/cridiv/eden-sessiond:v0.1.0` / `:latest`), or you can build from [`history/Dockerfile`](history/Dockerfile) and [`platform/image/Containerfile`](platform/image/Containerfile).

Add both services to your `cluster.toml` (see [`platform/deploy/cluster.toml.example`](platform/deploy/cluster.toml.example)):

```toml
[[cluster.guest_services]]
name = "virtax-sessiond"
image = "ghcr.io/cridiv/eden-sessiond:v0.1.0"
command = ["/bin/virtax-sessiond"]
hooks = ["before-capture", "after-start-from-point", "after-wake"]
keeps = "/var/lib/eden"

[[cluster.host_services]]
name = "eden-history"
at = "169.254.169.254"
image = "ghcr.io/cridiv/eden-history:v0.1.0"
command = ["/bin/historyd"]
config = { dataDir = "/var/lib/virtax/services/host/eden-history/data" }
```

Apply with `virtax-install up cluster.toml`. _(Keep `dataDir` outside the service `files/` directory so history persists across image updates.)_

### Launch a tracked machine

Attach `virtax-sessiond` when creating your `oci` machine (pass app environment variables inside `env` because Virtax starts guest services with a clean environment):

```bash
--service virtax-sessiond \
--config 'virtax-sessiond={"manifest":"/app/eden.yaml","history":"http://169.254.169.254","stateDir":"/var/lib/eden","env":{"DATABASE_URL":"postgres://postgres:postgres@127.0.0.1:5432/eden?sslmode=disable"}}'
```

_(Note: `platform/scripts/install-server.sh` and `platform/scripts/demo.sh` are placeholder scaffolds; use [`platform/deploy/cluster.toml.example`](platform/deploy/cluster.toml.example) and the steps above for cluster deployment.)_

---

## Repository Layout

One Go 1.26 module at the repository root (`module github.com/cridiv/Eden`):

```text
Eden/
├── LICENSE                                 # MIT License
├── go.mod                                  # module github.com/cridiv/Eden (Go 1.26)
├── install.sh                              # One-line binary installer (GitHub Releases + SHA-256)
├── .github/workflows/ci.yml                # Push/PR CI: full -race Go suite + 7-scenario Postgres 16 Docker lab
├── .github/workflows/release.yml           # Tag-triggered CLI release & ghcr.io image publisher
├── skills/eden/SKILL.md                    # Portable AI Agent Skill for Claude Code, Codex, Cursor, etc.
├── results/demo-transcript.txt             # Raw unedited 4-VM Virtax 0.1.22 demo transcript
├── tests/                                  # Full test suites & reproducible integration labs
│   ├── shared/                             # Contract, manifest & fixture tests
│   ├── history/                            # Storage, whoIs, lineage, 7-conflict e2e matrix, db_merge tests
│   ├── pgcapture/                          # Postgres logical decoding & slot-isolation tests
│   ├── docker/                             # 4-Postgres 16 live integration lab (./tests/docker/run.sh)
│   └── boxd/                               # Multi-VM cloud benchmark probe
├── app/                                    # Website (eden.boxd.sh) & official Eden brand assets
├── shared/                                 # Shared contracts between history & platform
│   ├── types.go                            # Commit, Checkpoint, ChangeSet, MergePlan, Conflict
│   ├── rpc.go                              # History HTTP + sessiond call contracts & error codes
│   ├── manifest.go                         # eden.yaml parser & validator
│   └── fixtures/                           # base, fork-a, fork-b, conflict JSON fixtures
├── history/                                # Private host service, merge engine & Postgres capture
│   ├── cmd/historyd/main.go                # Virtax host-service entrypoint (--listen, --config, --worker)
│   ├── Dockerfile                          # Static /bin/historyd + git container image
│   ├── db.go                               # SQLite WAL store (machines, commits, checkpoints, blobs, events)
│   ├── blobs.go                            # SHA-256 content-addressed disk blob store
│   ├── whois.go / whois_virtax.go          # Zero-trust caller IP -> Virtax Hosted/WhoIs verification
│   ├── lineage.go                          # Common-base ancestry & complete-checkpoint resolution
│   ├── merge_text.go                       # Three-way text merging via git merge-file
│   ├── diff.go                             # Multi-commit flattening & three-way diff engine
│   ├── planner.go                          # Merge planner, untracked gate & conflict resolution
│   ├── db_merge.go                         # Deterministic migration ordering & single-tx Postgres apply
│   ├── server.go                           # HTTP API routes & identity middleware
│   └── pgcapture/                          # Exportable Postgres logical decoding capture package
└── platform/                               # Virtax integration, guest daemon & CLI
    ├── cmd/eden/main.go                    # eden CLI entrypoint
    ├── cmd/virtax-sessiond/main.go         # Guest service entrypoint
    ├── internal/
    │   ├── cli/                            # status, checkpoint, fork, commit, log, diff, merge, version
    │   ├── virtax/                         # Virtax 0.1.22 gRPC client & generated bindings
    │   ├── capture/                        # File, deterministic npm lockfile, migration & service capture
    │   ├── sessiond/                       # Guest gRPC server, hooks, pgcapture wiring, Apply, RunTests
    │   └── hooks/                          # Virtax lifecycle hook scaffold
    ├── proto/                              # Vendored Virtax 0.1.22 protos & eden/sessiond.proto
    ├── examples/demo-app/                  # Runnable Node + Postgres demo app & fork changes
    ├── deploy/cluster.toml.example         # Virtax 0.1.22 single-node cluster config
    └── image/Containerfile                 # virtax-sessiond guest-service image
```

---

## Honest v1 Scope

- **Single worker & focused stack:** Built for one Virtax worker and one full-stack runtime (files, Git, npm packages, Postgres, and services declared in `eden.yaml`).
- **Clean service restarts on merge:** Services restart when applied to a merged VM; in-memory process state and open TCP connections are not preserved across merges.
- **Postgres prerequisites:** Merged tables require primary keys, `wal_level=logical`, and `REPLICA IDENTITY FULL` for full old-row tracking.
- **Auto-increment key collisions:** Two forks inserting new rows that receive the same generated primary key are safely caught as a `row_pk_collision` conflict rather than silently overwritten.
- **External side effects & secrets:** Outbound effects (sent emails, third-party API calls) cannot be rolled back, and secrets should live outside tracked paths because tracked file blobs are stored in `eden-history`.
- **Declared services only:** Service diffs track entries declared in `eden.yaml`; ad-hoc processes started outside the manifest are not captured.

---

## Roadmap

| Item                                                                                  | Priority | Status                                                       |
| ------------------------------------------------------------------------------------- | -------- | ------------------------------------------------------------ |
| Guest fork hooks & zero-trust `Hosted.WhoIs` identity                                 | Must     | **Done** — verified live on Virtax 0.1.22                    |
| Durable history ledger, SHA-256 blobs & lineage                                       | Must     | **Done** — SQLite WAL + disk blob store verified             |
| File, lockfile, package & service diffs + `git merge-file`                            | Must     | **Done** — verified live with deterministic npm lock parsing |
| Postgres logical decoding row capture & transactional merge                           | Must     | **Done** — verified live on Postgres 15 & 16                 |
| `status`, `checkpoint`, `fork`, `commit`, `log`, `diff`, `merge` CLI + AI Agent Skill | Must     | **Done** — verified live across 4 VMs + conflict `--resolve` |
| Web UI for branch graph & visual conflict resolution                                  | Nice     | Planned                                                      |
| `blame`, `cherry-pick`, `revert`                                                      | Later    | Planned                                                      |
| Multi-worker clusters & merging unrelated machines                                    | Later    | Planned                                                      |

---

## Built for the Virtax Holiday Hackathon

Built from scratch for the **[Virtax Holiday Hackathon](https://virtax.dev/hackathon/)** (21 December 2026 – 2 January 2027) by:

- **James** _(Engineer 1)_ — `shared/` contracts, `eden-history` (`historyd`), SQLite WAL ledger, SHA-256 blob store, Virtax `Hosted.WhoIs` identity, three-way merge planner, `history/pgcapture` logical decoding, and atomic transactional `db_merge`.
- **Joshua** _(Engineer 2)_ — `eden` CLI, `virtax-sessiond` guest daemon, Virtax 0.1.22 control/init gRPC integration, file/npm/service capture, apply & test runner, cluster deployment config, and demo app.

### Third-party software & libraries

- **Virtax 0.1.22** & vendored gRPC protocol definitions (`platform/proto/virtax/`)
- **Go 1.26** standard library
- **`modernc.org/sqlite`** — pure-Go SQLite driver for `historyd`
- **`github.com/jackc/pgx/v5`** — PostgreSQL driver for logical decoding and transactional apply
- **`google.golang.org/grpc`** & **`google.golang.org/protobuf`** — Virtax Control/Init/Hosted gRPC communication
- **`gopkg.in/yaml.v3`** — `eden.yaml` manifest parsing
- **`git` (`git merge-file`)** — three-way line-level text merging
- **PostgreSQL 15/16 (`test_decoding`)**, **Node.js 20**, **Express**, and **`pg`** — demo application stack
