#!/bin/sh
set -eu

release_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
env_file=${FLOWX_ENV_FILE:-/etc/flowx/flowx.env}
compose_file="$release_dir/compose.prod.yml"

test -n "${FLOWX_IMAGE_TAG:-}"
test -n "${FLOWX_REGISTRY:-}"
test -r "$env_file"

lock_dir=/tmp/flowx-deploy.lock.d
if ! mkdir "$lock_dir" 2>/dev/null; then
  echo "another FlowX deployment is running" >&2
  exit 1
fi
trap 'rmdir "$lock_dir" 2>/dev/null || true' EXIT INT TERM

cd "$release_dir"
export FLOWX_ENV_FILE="$env_file"

docker compose -f "$compose_file" config --quiet
docker compose -f "$compose_file" pull

if [ "${RUN_MIGRATIONS:-1}" = "1" ]; then
  docker compose -f "$compose_file" --profile tools run --rm migrator postgres status
  docker compose -f "$compose_file" --profile tools run --rm migrator postgres up
  docker compose -f "$compose_file" --profile tools run --rm migrator clickhouse status
  docker compose -f "$compose_file" --profile tools run --rm migrator clickhouse up
fi

docker compose -f "$compose_file" up -d --remove-orphans

attempt=0
until wget -qO- http://127.0.0.1:${FLOWX_HTTP_PORT:-8080}/health/ready >/dev/null; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 60 ]; then
    docker compose -f "$compose_file" ps
    docker compose -f "$compose_file" logs --tail=100 control-api traffic-gateway nginx
    exit 1
  fi
  sleep 2
done

echo "FlowX ${FLOWX_IMAGE_TAG} deployed"
