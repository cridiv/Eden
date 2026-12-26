# vmgit: work split

*25 Dec 2026 · @Gray*

One engineer stores and merges changes; the other captures them and drives Virtax.

## Agree these first, together

- [ ] Commit format
- [ ] Calls between the CLI, `virtax-sessiond` and the history service
- [ ] The `vmgit.yaml` manifest

With these fixed, Engineer 1 can build the merge against hand-written sample commits while Engineer 2 sets up Virtax.

## Engineer 1: backend

Owns the history service and the merge engine.

- [ ] Commit storage and file contents by hash
- [ ] Fork lineage
- [ ] Three-way comparison and conflict detection
- [ ] Postgres row capture inside `virtax-sessiond`
- [ ] Database row and migration merging
- [ ] Conflict test cases

## Engineer 2: platform and CLI

Owns the Virtax setup, `virtax-sessiond` and the `vmgit` CLI.

- [ ] Server and Virtax installation
- [ ] Guest and host service packaging
- [ ] Fork hooks
- [ ] File, package and service capture
- [ ] `checkpoint`, `fork`, `commit`, `log`, `diff` and `merge` commands
- [ ] Applying a merge to a new fork and running tests
- [ ] Demo app and install script

## Schedule

Submissions close on 2 January at 23:59 CET ([rules](https://virtax.dev/hackathon/)).

| Date | Engineer 1 | Engineer 2 |
| --- | --- | --- |
| 26 Dec | Commit format, sample data | Server, Virtax, fork hook test |
| 27–28 Dec | History service, comparison logic | `virtax-sessiond`, file and package capture |
| 29–30 Dec | Database capture and merge | CLI, apply and verify |
| 31 Dec | Both: first full merge, end to end | Both: first full merge, end to end |
| 1 Jan | Conflict cases and fixes | Demo app, install script |
| 2 Jan | README, video, early submission | README, video, early submission |

If behind on 30 December: drop database row merging and keep migrations, files and packages.
