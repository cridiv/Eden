# Production image for Eden's history host service (eden-history).
#
# Build from the repository root:
#   docker build -f history/Dockerfile -t eden-history .
#
# Example Virtax cluster.toml entry:
#   [[cluster.host_services]]
#   name = "eden-history"
#   at = "169.254.169.254"
#   image = "<your-registry>/eden-history:latest"
#   command = ["/bin/historyd"]
#
# Virtax starts historyd with:
#   /bin/historyd --listen=<addr> --config=<path-to-JSON-file> --worker=<unix-socket>
# git is included in the runtime stage so historyd can run `git merge-file`.

FROM golang:1.26-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY shared ./shared
COPY history ./history

RUN CGO_ENABLED=0 go build -o /out/historyd ./history/cmd/historyd

FROM alpine:3.20
RUN apk add --no-cache git ca-certificates
COPY --chmod=755 --from=builder /out/historyd /bin/historyd
ENTRYPOINT ["/bin/historyd"]
