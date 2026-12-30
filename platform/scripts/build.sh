#!/usr/bin/env sh
set -eu

cd "$(dirname "$0")/../.."

mkdir -p platform/bin
CGO_ENABLED=0 go build -o platform/bin/eden ./platform/cmd/eden
CGO_ENABLED=0 go build -o platform/bin/virtax-sessiond ./platform/cmd/virtax-sessiond
CGO_ENABLED=0 go build -o platform/bin/eden-history ./platform/cmd/eden-history-host
