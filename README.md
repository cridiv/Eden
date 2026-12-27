# Eden: pull requests for running machines

Fork a [Virtax](https://virtax.dev/) machine, let agents or people work in each fork, then see what changed, merge the changes and verify the result.

> **Status:** design stage. Everything below is planned unless the status table says it is done.

`Eden` is the project name. The in-machine daemon is `virtax-sessiond`.

## Why

Virtax can fork a running machine, so several agents can start from the same live state. Their results then sit in separate machines.

Git can merge the code. It does not record that one fork added a database column, another installed a library and a third started a new worker. `Eden` records those changes and merges them.

## How it looks

Planned CLI:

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

To be written once the first build runs. It will cover installing Virtax, registering the guest and host services in `cluster.toml` and running the demo.

## Limitations

- One application stack: files, Git, Postgres and declared services
- One worker
- Services restart during a merge, so in-memory sessions are lost
- Two forks inserting rows can receive the same generated ID. The first version reports this as a conflict.
- Side effects outside the machine, such as sent emails or external API writes, cannot be merged or undone
- Secrets must stay out of tracked paths, because tracked content is stored in history

## Roadmap

| Item | Priority | Status |
| --- | --- | --- |
| Fork hook reaches the history service | Must | Not started |
| Lineage and checkpoints | Must | Not started |
| File and package diffs | Must | Not started |
| Database row and migration diffs | Must | Not started |
| Merge dry run, apply and verify | Must | Not started |
| `log` and `diff` in the CLI | Must | Not started |
| Web view of branches and conflicts | Nice | Not started |
| `blame`, `cherry-pick`, `revert` | Later | Not started |
| Multiple workers, combining unrelated machines | Later | Not started |

## Built during the hackathon

Built for the [virtax holiday hackathon](https://virtax.dev/hackathon/) (21 December 2026 to 2 January 2027). This section will list what was built during the event and any earlier or third-party code used.
