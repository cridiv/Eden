# Eden: build plan

The target is one full merge working end to end by 31 December. Dates are CET.

## Repository layout

One Go module at the repo root (`module eden`). Contracts live in `shared/`.
Each engineer works in a separate folder so changes do not collide: `backend/`
for James and `platform/` for Joshua.

```text
Eden/
├── go.mod                          # module eden
├── README.md  PLAN.md
├── shared/                         # contracts, agreed first by both
│   ├── types.go                    # Commit, Checkpoint, ChangeSet, MergePlan, Conflict
│   ├── rpc.go                      # history service and sessiond call contracts
│   ├── manifest.go                 # eden.yaml structs, parser and validation
│   ├── fixtures/                   # sample base/fork-a/fork-b/conflict commits
│   └── fixtures_test.go
├── backend/                        # James (Engineer 1)
│   ├── cmd/eden-history/main.go    # history service entrypoint (host service)
│   └── internal/
│       ├── history/                # SQLite store, SHA-256 store, lineage, whoIs, HTTP API
│       ├── merge/                  # three-way compare, conflicts, plan, git merge-file
│       └── pgdb/                   # Postgres logical decoding, rows, migrations
└── platform/                       # Joshua (Engineer 2)
    ├── cmd/
    │   ├── eden/main.go            # CLI entrypoint
    │   └── virtax-sessiond/main.go # guest service entrypoint
    ├── internal/
    │   ├── cli/                    # checkpoint, fork, commit, log, diff, merge
    │   ├── virtax/                 # Virtax SDK / control API client
    │   ├── capture/                # file, package and service snapshots
    │   ├── hooks/                  # before-capture, after-start-from-point, after-wake
    │   └── sessiond/               # guest server, seal, apply, run-tests, history
    ├── examples/
    │   ├── eden.yaml               # sample manifest
    │   └── demo-app/               # demo web app + Postgres + worker
    ├── image/                      # oci image: Git + Postgres + virtax-sessiond
    ├── deploy/                     # cluster.toml.example
    └── scripts/                    # build.sh, install-server.sh, demo.sh
```

Rules:

- `shared/` is the only package imported by both sides; change it by agreement.
- Each engineer commits only inside their own folder, so the two streams do not conflict.
- `internal/` under each folder keeps packages private to that area.
- The CLI calls `sessiond` and Virtax through `shared/` contracts and never imports `backend/`.

## Shared contracts (26 Dec, both)

Write these in a `shared/` package before splitting up.

| Contract | Contents |
| --- | --- |
| Commit | id, parent, actor, why, ran, changes (files, packages, database, services), tests |
| Checkpoint | checkpoint ID, commit ID, Virtax point ID, complete or incomplete |
| Merge plan | changes to apply, conflicts, migrations in order, services to restart |
| `sessiond` calls | Commit, Status, Seal, Apply, RunTests, History |
| History service calls | save and read commits, save and read file contents, record lineage, plan a merge |
| Manifest | `eden.yaml`: tracked paths, database, services, test command |

The laptop can’t reach the history service directly, so the CLI reads history through `sessiond` in a running machine.

## James: history service and merge engine

### 26 Dec: data model

- [ ] Define the shared types with Joshua
- [ ] Write sample commits for base, A and B, including one conflict

**Done when:** the samples pass `go vet` and Go tests.

### 27–28 Dec: history service

- [ ] Store commits and lineage in SQLite (`database/sql` + `modernc.org/sqlite`)
- [ ] Store file contents by SHA-256 hash
- [ ] Identify callers with `whoIs`, never by an ID the caller sends
- [ ] Find the common base of two machines, and refuse if there is none
- [ ] Compare files and packages three ways
- [ ] Merge text files changed by both with `git merge-file`

**Done when:** the samples give the expected plan and conflict.

### 29–30 Dec: database

- [ ] Capture row changes with Postgres logical decoding, inside `sessiond`
- [ ] Record migration files as schema changes
- [ ] Compare rows by primary key
- [ ] Order migrations, then apply row changes in one transaction
- [ ] Report duplicate IDs and same-row edits as conflicts

**Done when:** a column migration from A and new rows from B both apply to a copy of base.

## Joshua: Virtax, `sessiond` and CLI

### 26 Dec: prove the platform

- [ ] Set up a server with KVM and kernel 6.17 or later, and install Virtax
- [ ] Build an empty guest service and host service with Go
- [ ] Register both in `cluster.toml`
- [ ] Fork a machine and confirm the fork hook reaches the host service

**Done when:** a fork reports itself with its new machine ID.

### 27–28 Dec: capture

- [ ] Read `eden.yaml`
- [ ] Hash tracked files and list installed packages and services
- [ ] Build a commit from the differences and send it, with file contents
- [ ] Seal checkpoints in `before-capture`, well within 5 seconds
- [ ] Record the parent checkpoint and reconnect after a fork

**Done when:** editing a file and installing a package in a fork appear in its history.

### 29–30 Dec: CLI and apply

- [ ] `checkpoint` and `fork`
- [ ] `commit`, `log` and `diff`
- [ ] `merge --dry-run`
- [ ] `merge`: fork base, apply the plan, restart services, run tests, capture on success
- [ ] Keep the failed fork and print why it failed

**Done when:** a file-only merge runs from one command.

## Integration and delivery

| When | Who | Checkpoint |
| --- | --- | --- |
| 26 Dec, end of day | Both | Contracts fixed, fork hook working |
| 28 Dec | Both | A real commit from a VM is stored and read back |
| 30 Dec | Both | File and package merge works on real forks |
| 31 Dec | Both | Full merge with database changes and tests |
| 1 Jan | James | Conflict, failed-test and untracked-change cases |
| 1 Jan | Joshua | Demo app and install script, tried on a clean server |
| 2 Jan | Both | README, video of up to three minutes, submit early |

Submissions close on 2 January at 23:59 CET ([rules](https://virtax.dev/hackathon/)).

## If you fall behind

Cut in this order:

1. Database row merging (keep migrations)
2. Package merging
3. The `diff` command’s formatting and other polish

Keep fork lineage, the three-way merge, conflict reporting and test verification.
