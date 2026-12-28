# Demo app

Small Node + Postgres app used by the Eden end-to-end demo (`PLAN.md`,
`platform/BUILD_PLAN.md`).

```text
demo-app/
├── eden.yaml                  # tracked-machine manifest (copy of ../eden.yaml)
├── package.json               # express, pg; start / worker / test scripts
├── migrations/001_init.sql    # orders table, REPLICA IDENTITY FULL
├── src/
│   ├── db.js                  # pg pool from DATABASE_URL
│   ├── checkout.js            # dependency-free order total (unit tested)
│   ├── server.js              # express API: GET /health, GET|POST /orders
│   └── worker.js              # marks pending orders notified in a loop
├── test/checkout.test.js      # node --test, no database needed
└── fork-changes/              # files copied into forks for the merge demo
    ├── eden.yaml              # fork B: adds the worker service
    ├── migrations/004_retry.sql  # fork A: adds orders.retry_count
    └── src/checkout.js        # fork A: uses order.retry_count
```

## Run it

Postgres must have `wal_level=logical` (row capture via logical decoding).
For local runs, `docker run --rm -e POSTGRES_PASSWORD=postgres -p 5432:5432 postgres:16 -c wal_level=logical`
works.

```sh
cd /app                     # the tracked root inside the machine
npm install
psql "$DATABASE_URL" -f migrations/001_init.sql
npm start                   # api on :8000
npm run worker              # marks pending orders notified
npm test                    # unit tests, no database needed
```

Try the API:

```sh
curl -s localhost:8000/health
curl -s -X POST localhost:8000/orders -H 'content-type: application/json' -d '{"customer":"ada","total":12.5}'
curl -s localhost:8000/orders
```

## Eden merge demo scenario

The base machine runs the app above with `eden.yaml` and one checkpoint
(`eden checkpoint web -m base`). Fork it twice (`eden fork <point> agent-a`,
`eden fork <point> agent-b`), then:

- **Fork A — migration + code**: copy `fork-changes/src/checkout.js` to
  `/app/src/checkout.js` and `fork-changes/migrations/004_retry.sql` to
  `/app/migrations/004_retry.sql`, then `eden commit agent-a -m "add retry count"`.
- **Fork B — package + service**: copy `fork-changes/eden.yaml` to
  `/app/eden.yaml`, add a dependency (for example `nodemailer@6.9.15`, updating
  `package-lock.json`), optionally insert a new row, then
  `eden commit agent-b -m "add email worker"`.
- **Merge**: `eden merge agent-a agent-b --into main --dry-run` to inspect the
  plan, then `eden merge agent-a agent-b --into main`. Eden forks the base
  checkpoint, applies A's migration and code, restores B's lockfile/package,
  starts the worker service, runs `npm test`, and checkpoints the merged fork.

The checkout function in `fork-changes/src/checkout.js` is a three-way text
merge case: base lacks `retry_count`, fork A adds it, fork B can change the
unrelated currency default, and the merge keeps both.
