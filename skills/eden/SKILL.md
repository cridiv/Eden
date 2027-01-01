---
name: eden
description: Use Eden ("Git for Virtual Machines") via the `eden` CLI to checkpoint, fork, commit, inspect, diff, and three-way merge live Virtax virtual machines—including source files, npm packages, Postgres schema migrations, live Postgres rows, and declared background services. Activate whenever the user wants to run parallel agents or branches on live VMs, inspect VM status or history, compare two forked VMs, merge forked VMs into a fresh verified machine, resolve VM merge conflicts, or configure `eden.yaml`.
---

# Eden — Git for Virtual Machines

Use this skill to drive the `eden` CLI safely against a [Virtax](https://virtax.dev/) cluster running `virtax-sessiond` (guest service) and `eden-history` (private host service at `169.254.169.254`).

Eden tracks **source files**, **npm packages & lockfiles**, **Postgres schema migrations**, **live Postgres row changes** (via logical decoding with zero app code changes), and **declared services** in `eden.yaml`. When merging two forks, Eden computes a three-way merge against their shared `base` checkpoint, forks a brand-new machine from `base`, applies recorded state changes in order (never replaying shell commands), restarts affected services, runs the manifest's test suite, and seals a new checkpoint only if tests pass.

---

## 1. Prerequisites & Installation

Before running any `eden` command, check that the CLI is installed and Virtax credentials are set:

```bash
eden version
```

If `eden` is not installed:

```bash
# Primary (recommended — requires Go 1.26+)
go install github.com/cridiv/Eden/platform/cmd/eden@v0.1.0

# Alternative (prebuilt macOS/Linux binary — no Go required)
curl -fsSL https://raw.githubusercontent.com/cridiv/Eden/main/install.sh | sh
```

Required environment variables for talking to the Virtax cluster:

```bash
export VIRTAX_API=<cluster-host>
export VIRTAX_API_KEY=<operator-key>
```

If either variable is missing, stop and ask the user to configure them rather than guessing endpoints or keys.

---

## 2. Exact CLI Reference

All commands resolve `<machine>` by either Virtax machine name (e.g. `web`, `agent-a`) or machine ID (`mch_...`).

| Command | Purpose |
| --- | --- |
| `eden version` | Print the installed CLI version (`-v`, `--version`). |
| `eden status <machine>` | Show machine ID, parent checkpoint, last checkpoint, pending changes, and any untracked items. |
| `eden checkpoint <machine> -m "<why>"` | Capture a Virtax point (`pnt_...`) and seal a paired Eden checkpoint (`cp_...`) and commit (`c_...`). Also accepts `--message` or `--why`. |
| `eden fork <point\|cp_id> <name> [--machine <proxy>]` | Fork a new live VM named `<name>` from a Virtax point (`pnt_...`) or Eden checkpoint (`cp_...`). **Note:** When passing a `cp_...` checkpoint ID, you MUST pass `--machine <proxy>` pointing to any running Eden-tracked VM so the CLI can resolve `cp_...` → `pnt_...`. |
| `eden commit <machine> -m "<why>"` | Record pending changes on `<machine>` as a commit paired with a captured checkpoint. Also accepts `--message` or `--why`. |
| `eden log <machine> [--oneline] [--json]` | Print commit and checkpoint history (newest first). Use `--json` when you need to parse IDs or test status programmatically. |
| `eden diff <a> <b> [--stat] [--machine <name>]` | Compare two forks (`<a>` and `<b>` can be machine names/IDs or checkpoint IDs) relative to their shared base checkpoint. Pass `--machine <name>` if both refs are checkpoint IDs rather than running machines. |
| `eden merge <a> <b> --into <name> [--dry-run] [--resolve <id>=a\|b\|base] [--machine <name>] [--ignore-untracked]` | Plan and apply a three-way merge of forks `<a>` and `<b>` onto a fresh VM named `<name>`. Repeat `--resolve` once per conflict. |

---

## 3. Safe Agent Workflow (Follow Strictly)

Always follow this sequence when orchestrating parallel work on live VMs:

1. **Inspect & checkpoint `base` first.**
   Run `eden status <base>` to verify the starting machine is healthy and clean, then capture a shared base checkpoint:
   ```bash
   eden checkpoint <base> -m "base"
   ```
2. **Fork isolated live VMs from that checkpoint.**
   ```bash
   eden fork <cp_base> agent-a --machine <base>
   eden fork <cp_base> agent-b --machine <base>
   ```
3. **Commit each fork before diffing or merging.**
   After changes are made inside a fork, check `eden status <fork>` and record a clear commit message:
   ```bash
   eden commit agent-a -m "add retry_count migration and checkout retries"
   eden commit agent-b -m "add email worker, formatTotal, and bob order"
   ```
4. **Inspect the diff and ALWAYS preview with `--dry-run` first.**
   ```bash
   eden diff agent-a agent-b --machine agent-a
   eden merge agent-a agent-b --into main --dry-run
   ```
   Review the printed `actions`, `migrations in order`, `services to restart`, `conflicts`, and `untracked` sections before executing a real merge.
5. **Apply into a brand-new target name.**
   ```bash
   eden merge agent-a agent-b --into main
   ```
   Eden forks a fresh VM from `<cp_base>`, applies files/lockfiles, runs migrations + merged Postgres rows in a single atomic transaction, restarts affected services, runs `test` from `eden.yaml`, and seals a checkpoint on `main` only when tests pass.
6. **Verify history after merge.**
   ```bash
   eden log main --oneline
   ```

---

## 4. Mandatory Guardrails

- **Never guess conflict winners.**
  If `eden merge ... --dry-run` reports any conflict, **STOP** and present each conflict clearly to the user:
  - Conflict ID and kind (`file`, `package`, `migration`, `service_port`, `row_update`, `row_delete_update`, or `row_pk_collision`).
  - What Fork A changed vs. what Fork B changed (and `base` if relevant).
  - Ask the user to pick `a`, `b`, or `base` for each conflict.
  Only re-run `eden merge` with `--resolve '<conflict-id>=<choice>'` after explicit user confirmation. Always single-quote conflict IDs containing JSON braces/quotes:
  ```bash
  eden merge conf-a conf-b --into conf-merged \
    --resolve 'conflict:row_update:orders:{"id":1}=a'
  ```
- **Never silently pass `--ignore-untracked`.**
  If a merge fails with `UNTRACKED_CHANGES`, run `eden status` on both forks, show the user what uncommitted changes exist, and recommend committing them (`eden commit <fork> -m "..."`). Only pass `--ignore-untracked` if the user explicitly asks to discard those pending changes from the merge.
- **Never overwrite or destroy source VMs to merge.**
  Always target a fresh machine name via `--into <new-name>` (for example `main`, `main-v2`, or `release-candidate`). `base`, `agent-a`, and `agent-b` remain completely untouched.
- **Inspect failed merges instead of retrying blindly.**
  If `Apply` or `RunTests` fails during `eden merge`, Eden intentionally leaves the failed target machine running so you can inspect logs, database state, and test output while keeping `base`, `agent-a`, and `agent-b` safe.

---

## 5. Worked Examples

### Example A: Parallel Two-Agent Clean Merge

```bash
# 1. Capture shared base checkpoint
eden checkpoint web -m "base"
# -> checkpoint cp_666848e805308dc9

# 2. Fork two live machines (code + Postgres + services cloned in milliseconds)
eden fork cp_666848e805308dc9 agent-a --machine web
eden fork cp_666848e805308dc9 agent-b --machine web

# 3. After Agent A adds migrations/004_retry.sql + edits src/checkout.js:
eden commit agent-a -m "add retry_count migration and retry logic"

# 4. After Agent B edits src/checkout.js + adds worker in eden.yaml + inserts order #10:
eden commit agent-b -m "add email worker and bob order"

# 5. Compare and preview the merge plan
eden diff agent-a agent-b --machine agent-a
eden merge agent-a agent-b --into main --dry-run

# 6. Execute merge (applies files, migration + rows in 1 Postgres tx, starts worker, runs tests)
eden merge agent-a agent-b --into main
eden log main --oneline
```

### Example B: Detecting & Resolving a Live Postgres Row Conflict

```bash
# Both forks modified the same Postgres row (orders id=1: paid vs cancelled)
eden merge conf-a conf-b --into conf-merged --dry-run
# Output:
#   conflicts:
#       conflict:row_update:orders:{"id":1}  row_update  orders:{"id":1}

# Ask the user whether to keep conf-a ("paid"), conf-b ("cancelled"), or base.
# Once the user confirms "a":
eden merge conf-a conf-b --into conf-merged \
  --resolve 'conflict:row_update:orders:{"id":1}=a'
```

---

## 6. `eden.yaml` Manifest Template

Every tracked machine needs an `eden.yaml` manifest declaring what Eden captures and verifies:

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

**Postgres requirements for row tracking:**
- `wal_level = logical` enabled on the Postgres server.
- Primary keys on every table whose rows should be merged.
- `REPLICA IDENTITY FULL` on tables where full before/after row comparisons are needed.
- Keep secrets (`.env`, private keys) outside tracked `files` paths because tracked file blobs are stored in `eden-history`.

---

## 7. Troubleshooting

| Error / Symptom | Cause | Fix |
| --- | --- | --- |
| `VIRTAX_API` / `VIRTAX_API_KEY` error | Environment variables not exported | Ask the user to export `VIRTAX_API` and `VIRTAX_API_KEY`. |
| `fork: resolving checkpoint cp_... needs a running proxy machine` | Passed a `cp_...` ID without `--machine` | Add `--machine <running-vm>` (e.g. `--machine web`) or pass the `pnt_...` point ID directly. |
| `UNTRACKED_CHANGES` | One or both forks have uncommitted changes | Run `eden status <a>` and `eden status <b>`, then `eden commit` the pending work (or ask the user before using `--ignore-untracked`). |
| `UNRELATED_MACHINES` | The two forks do not share a common base checkpoint | Verify both machines were forked from a common checkpoint via `eden log <a>` and `eden log <b>`. |
| `INCOMPLETE_CHECKPOINT` | A `before-capture` hook timed out or `Seal` did not finish | Capture a fresh checkpoint (`eden checkpoint <machine> -m "..."`) before forking or merging. |
| `IDENTITY_MISMATCH` (`403`) | `eden-history` verified the caller's live IP via Virtax `WhoIs` and rejected a mismatched machine ID | Ensure `virtax-sessiond` is talking to `http://169.254.169.254` from inside its own Virtax VM and restart the guest service if stale. |
| `merge: --resolve wants <conflict-id>=a\|b\|base` | Invalid resolution format or unsupported choice | Use exact conflict ID from `--dry-run` with `=a`, `=b`, or `=base`, wrapped in single quotes if it contains JSON. |
