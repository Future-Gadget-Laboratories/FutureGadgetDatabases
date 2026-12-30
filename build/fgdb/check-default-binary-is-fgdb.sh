#!/usr/bin/env bash
# Check configured Bazel dependency labels for the four shipped entry points.
set -euo pipefail

if [[ $# -ne 2 ]]; then
  echo "usage: check-default-binary-is-fgdb.sh GRAPH_FILE QUERY_STATUS" >&2
  exit 2
fi

graph_file=$1
query_status=$2
if [[ ! $query_status =~ ^[0-9]+$ ]] || [[ $query_status -ne 0 ]]; then
  echo "dependency query failed (status ${query_status})" >&2
  exit 1
fi
if [[ ! -f $graph_file || ! -s $graph_file ]]; then
  echo "dependency query output must be a non-empty regular file" >&2
  exit 1
fi

targets=(
  '//pkg/cmd/fgdb:fgdb'
  '//pkg/cmd/cockroach:cockroach'
  '//pkg/cmd/cockroach-oss:cockroach-oss'
  '//pkg/cmd/cockroach-short:cockroach-short'
)
for target in "${targets[@]}"; do
  target_without_prefix=${target#//}
  if ! grep -Eq "^(@@?[^/]+)?//${target_without_prefix}([[:space:]]|$)" "$graph_file"; then
    echo "dependency query output is missing ${target}" >&2
    exit 1
  fi
done

set +e
grep -E '//pkg/(ccl|ui/distccl|ui/workspaces/db-console/ccl|fgdbtest)([/ :]|$)' "$graph_file"
scan_status=$?
set -e
if [[ $scan_status -eq 0 ]]; then
  echo "dependency query output contains a forbidden dependency" >&2
  exit 1
elif [[ $scan_status -ne 1 ]]; then
  echo "dependency query scan failed" >&2
  exit 1
fi

echo "FGDb binary dependency checks passed"
