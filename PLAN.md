# vmgit: build plan

The target is one full merge working end to end by 31 December. Dates are CET.

## Shared contracts (26 Dec, both)

Write these in a `shared/` package before splitting up.

| Contract | Contents |
| --- | --- |
| Commit | id, parent, actor, why, ran, changes (files, packages, database, services), tests |
| Checkpoint | checkpoint ID, commit ID, Virtax point ID, complete or incomplete |
| Merge plan | changes to apply, conflicts, migrations in order, services to restart |
| `sessiond` calls | Commit, Status, Seal, Apply, RunTests, History |
| History service calls | save and read commits, save and read file contents, record lineage, plan a merge |
| Manifest | `vmgit.yaml`: tracked paths, database, services, test command |

The laptop can’t reach the history service directly, so the CLI reads history through `sessiond` in a running machine.

## Engineer 1: history service and merge engine

### 26 Dec: data model

- [ ] Define the shared types with Engineer 2
- [ ] Write sample commits for base, A and B, including one conflict

**Done when:** the samples pass type checks.

### 27–28 Dec: history service

- [ ] Store commits and lineage in SQLite (`bun:sqlite`)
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

## Engineer 2: Virtax, `sessiond` and CLI

### 26 Dec: prove the platform

- [ ] Set up a server with KVM and kernel 6.17 or later, and install Virtax
- [ ] Build an empty guest service and host service with Bun
- [ ] Register both in `cluster.toml`
- [ ] Fork a machine and confirm the fork hook reaches the host service

**Done when:** a fork reports itself with its new machine ID. If this isn’t working within half a day, switch the services to Go.

### 27–28 Dec: capture

- [ ] Read `vmgit.yaml`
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
| 1 Jan | Engineer 1 | Conflict, failed-test and untracked-change cases |
| 1 Jan | Engineer 2 | Demo app and install script, tried on a clean server |
| 2 Jan | Both | README, video of up to three minutes, submit early |

Submissions close on 2 January at 23:59 CET ([rules](https://virtax.dev/hackathon/)).

## If you fall behind

Cut in this order:

1. Database row merging (keep migrations)
2. Package merging
3. The `diff` command’s formatting and other polish

Keep fork lineage, the three-way merge, conflict reporting and test verification.
