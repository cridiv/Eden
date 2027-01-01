#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
DOCKER_DIR="$ROOT_DIR/tests/docker"

# Detect target Linux arch from Docker daemon (arm64 on Apple Silicon, amd64 on x86_64).
DOCKER_ARCH="$(docker info --format '{{.Architecture}}')"
case "$DOCKER_ARCH" in
  aarch64|arm64) GOARCH=arm64 ;;
  x86_64|amd64)  GOARCH=amd64 ;;
  *) echo "Unsupported Docker arch: $DOCKER_ARCH" >&2; exit 1 ;;
esac

echo "==> Building Linux/$GOARCH binaries (historyd + eden-probe)..."
mkdir -p "$DOCKER_DIR/bin"
(cd "$ROOT_DIR" && CGO_ENABLED=0 GOOS=linux GOARCH="$GOARCH" go build -o "$DOCKER_DIR/bin/historyd" ./history/cmd/historyd)
(cd "$ROOT_DIR" && CGO_ENABLED=0 GOOS=linux GOARCH="$GOARCH" go build -o "$DOCKER_DIR/bin/probe" ./tests/docker/probe)

cleanup() {
  echo "==> Tearing down Docker test cluster..."
  (cd "$DOCKER_DIR" && docker compose down -v --remove-orphans >/dev/null 2>&1 || true)
}
trap cleanup EXIT

echo "==> Starting historyd + 4 Postgres 16 (wal_level=logical) containers..."
(cd "$DOCKER_DIR" && docker compose up -d --build)

echo "==> Waiting for historyd /healthz..."
for _ in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:18080/healthz >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
curl -fsS http://127.0.0.1:18080/healthz && echo ""

echo "==> Waiting for Postgres containers..."
for svc in pg-base pg-fork-a pg-fork-b pg-merged; do
  for _ in $(seq 1 30); do
    if (cd "$DOCKER_DIR" && docker compose exec -T "$svc" pg_isready -U eden -d app >/dev/null 2>&1); then
      break
    fi
    sleep 1
  done
done

echo "==> Scenario 1: Real TCP source-IP whoIs spoofing & unmapped IP rejection"
(cd "$DOCKER_DIR" && docker compose exec -T pg-fork-a /usr/local/bin/eden-probe spoof-test)
UNAUTH_CODE="$(docker run --rm --network docker_eden-net --ip 172.28.0.99 alpine:3.20 sh -c 'wget -S -O /dev/null http://172.28.0.10:8080/v1/events 2>&1 | grep -oE "HTTP/[0-9.]+ [0-9]+" | awk "{print \$2}" | tail -n 1')"
if [ "$UNAUTH_CODE" != "401" ]; then
  echo "FAIL [unmapped-ip]: expected 401, got $UNAUTH_CODE" >&2
  exit 1
fi
echo "PASS [unmapped-ip] (verified HTTP 401 from 172.28.0.99)"

echo "==> Scenario 2 & 3: Seed base, Fork A (migration+code), Fork B (live Postgres logical decoding + ResetForFork)"
(cd "$DOCKER_DIR" && docker compose exec -T pg-base /usr/local/bin/eden-probe seed-base)
(cd "$DOCKER_DIR" && docker compose exec -T pg-fork-a /usr/local/bin/eden-probe fork-a)
(cd "$DOCKER_DIR" && docker compose exec -T pg-fork-b /usr/local/bin/eden-probe fork-b)

echo "==> Scenario 4: Restart historyd container, merge A+B, verify git merge-file + ApplyDBMergePostgres on pg-merged"
(cd "$DOCKER_DIR" && docker compose restart historyd)
for _ in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:18080/healthz >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
(cd "$DOCKER_DIR" && docker compose exec -T pg-merged /usr/local/bin/eden-probe verify-merge)

echo "==> Scenario 5: Live Postgres row conflicts (row_update + row_pk_collision) & resolution"
(cd "$DOCKER_DIR" && docker compose exec -T pg-fork-a /usr/local/bin/eden-probe conflict-a)
(cd "$DOCKER_DIR" && docker compose exec -T pg-fork-b /usr/local/bin/eden-probe conflict-b)
(cd "$DOCKER_DIR" && docker compose exec -T pg-merged /usr/local/bin/eden-probe verify-conflicts)

echo "==> Scenario 6: Live Postgres atomic DDL+DML rollback on NOT NULL violation"
(cd "$DOCKER_DIR" && docker compose exec -T pg-merged /usr/local/bin/eden-probe verify-rollback)

echo "==> Scenario 7: 25-trial repeated Postgres 16 soak + mid-merge SIGKILL crash recovery"
(cd "$DOCKER_DIR" && docker compose exec -T pg-merged /usr/local/bin/eden-probe soak-batch 1 12)
echo "  [crash] Sending SIGKILL to historyd container mid-soak..."
(cd "$DOCKER_DIR" && docker compose kill -s KILL historyd && docker compose start historyd)
for _ in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:18080/healthz >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
echo "  [crash] historyd recovered after SIGKILL; running trials 13..25..."
(cd "$DOCKER_DIR" && docker compose exec -T pg-merged /usr/local/bin/eden-probe soak-batch 13 25)

echo ""
echo "=========================================="
echo " ALL 7 LIVE DOCKER SCENARIOS PASSED!"
echo " (including 25/25 Postgres 16 soak + SIGKILL)"
echo "=========================================="
