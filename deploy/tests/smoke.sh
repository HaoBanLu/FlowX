#!/bin/sh
set -eu
base=${FLOWX_SMOKE_BASE_URL:?FLOWX_SMOKE_BASE_URL is required}
curl --fail --silent --show-error "$base/health/live" >/dev/null
curl --fail --silent --show-error "$base/health/ready" >/dev/null
curl --fail --silent --show-error "$base/api/v1/system/info" | grep -q 'control-api'
curl --fail --silent --show-error "$base/trafficback" | grep -q '暂无可用内容'
echo "FlowX smoke checks passed"
