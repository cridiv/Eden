#!/usr/bin/env sh
# Regenerate Go bindings for the vendored Virtax protos.
#
# Protos come from the npm package matching the cluster release:
#   npm pack virtax@0.1.22 --pack-destination platform/.virtax
#   tar -xzf platform/.virtax/virtax-0.1.22.tgz -C platform/.virtax
# Copy the needed files from package/proto/virtax into platform/proto/virtax.
#
# Tools: protoc, protoc-gen-go, protoc-gen-go-grpc. If platform/.virtax holds
# them (protoc/bin), this script uses them; otherwise it expects them on PATH.
set -eu
cd "$(dirname "$0")/../.."

PROTOC="${PROTOC:-}"
if [ -z "$PROTOC" ] && [ -x platform/.virtax/protoc/bin/protoc.exe ]; then
  PROTOC=platform/.virtax/protoc/bin/protoc.exe
elif [ -z "$PROTOC" ] && [ -x platform/.virtax/protoc/bin/protoc ]; then
  PROTOC=platform/.virtax/protoc/bin/protoc
fi
PROTOC="${PROTOC:-protoc}"

PLUGIN_FLAGS=""
for plugin in protoc-gen-go protoc-gen-go-grpc; do
  if [ -x "platform/.virtax/protoc/bin/$plugin.exe" ]; then
    PLUGIN_FLAGS="$PLUGIN_FLAGS --plugin=$plugin=platform/.virtax/protoc/bin/$plugin.exe"
  elif [ -x "platform/.virtax/protoc/bin/$plugin" ]; then
    PLUGIN_FLAGS="$PLUGIN_FLAGS --plugin=$plugin=platform/.virtax/protoc/bin/$plugin"
  fi
done

INCLUDES="-I platform/proto"
if [ -d platform/.virtax/protoc/include ]; then
  INCLUDES="$INCLUDES -I platform/.virtax/protoc/include"
fi

MAPPINGS="
Mvirtax/control/machine.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/control/machine
Mvirtax/control/point.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/control/point
Mvirtax/control/disk.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/control/disk
Mvirtax/control/inside.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/control/inside
Mvirtax/machine/machine.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/machine
Mvirtax/machine/model.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/machine
Mvirtax/cluster/cluster.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/cluster
Mvirtax/cluster/ingress.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/cluster
Mvirtax/cluster/access.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/cluster
Mvirtax/cluster/storage.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/cluster
Mvirtax/cluster/changes.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/cluster
Mvirtax/init/guest.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/initpb
Mvirtax/init/init.proto=github.com/cridiv/Eden/platform/internal/virtax/pb/initpb
Meden/sessiond.proto=github.com/cridiv/Eden/platform/internal/sessiond/pb
"

MAP_FLAGS=""
for mapping in $MAPPINGS; do
  MAP_FLAGS="$MAP_FLAGS --go_opt=$mapping --go-grpc_opt=$mapping"
done

FILES="
virtax/control/machine.proto
virtax/control/point.proto
virtax/control/disk.proto
virtax/control/inside.proto
virtax/machine/machine.proto
virtax/machine/model.proto
virtax/cluster/cluster.proto
virtax/cluster/ingress.proto
virtax/cluster/access.proto
virtax/cluster/storage.proto
virtax/cluster/changes.proto
virtax/init/guest.proto
virtax/init/init.proto
eden/sessiond.proto
"

mkdir -p platform/internal/virtax/pb platform/internal/sessiond/pb

"$PROTOC" $INCLUDES $PLUGIN_FLAGS $MAP_FLAGS \
  --go_out=. --go_opt=module=github.com/cridiv/Eden \
  --go-grpc_out=. --go-grpc_opt=module=github.com/cridiv/Eden \
  $FILES

echo "generated Virtax and eden.sessiond Go bindings under platform/internal"
