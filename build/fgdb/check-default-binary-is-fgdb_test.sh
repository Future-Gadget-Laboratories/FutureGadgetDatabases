#!/usr/bin/env bash
# Exercise the dependency graph checker with stubbed cquery output.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
check=${root}/check-default-binary-is-fgdb.sh
graph=${tmp}/graph.txt

cat >"$graph" <<'GRAPH'
//pkg/cmd/fgdb:fgdb
//pkg/cmd/cockroach:cockroach
//pkg/cmd/cockroach-oss:cockroach-oss
//pkg/cmd/cockroach-short:cockroach-short
//pkg/cli:cli
GRAPH
bash "$check" "$graph" 0 >/dev/null

expect_failure() {
  if bash "$check" "$graph" "$1" >"${tmp}/out" 2>"${tmp}/err"; then
    echo "accepted invalid dependency graph: $2" >&2
    exit 1
  fi
  grep -q "$2" "${tmp}/err"
}

expect_failure 1 'dependency query failed'
empty=${tmp}/empty.txt
: >"$empty"
if bash "$check" "$empty" 0 >"${tmp}/out" 2>"${tmp}/err"; then
  echo 'accepted empty query output' >&2
  exit 1
fi
grep -q 'non-empty regular file' "${tmp}/err"

if bash "$check" "$tmp" 0 >"${tmp}/out" 2>"${tmp}/err"; then
  echo 'accepted directory as query output' >&2
  exit 1
fi
grep -q 'non-empty regular file' "${tmp}/err"

cat >"${tmp}/prefix-only.txt" <<'GRAPH'
//pkg/cmd/fgdb:fgdb_lib
//pkg/cmd/fgdb:fgdb_disallowed_imports_test
//pkg/cmd/cockroach:cockroach_lib
//pkg/cmd/cockroach:cockroach_disallowed_imports_test
//pkg/cmd/cockroach-oss:cockroach-oss_lib
//pkg/cmd/cockroach-oss:cockroach-oss_disallowed_imports_test
//pkg/cmd/cockroach-short:cockroach-short_lib
//pkg/cmd/cockroach-short:cockroach-short_disallowed_imports_test
GRAPH
if bash "$check" "${tmp}/prefix-only.txt" 0 >"${tmp}/out" 2>"${tmp}/err"; then
  echo 'accepted labels that only share required target prefixes' >&2
  exit 1
fi
grep -q 'missing //pkg/cmd/fgdb:fgdb' "${tmp}/err"

cp "$graph" "${tmp}/incomplete.txt"
grep -v 'cockroach-short' "${tmp}/incomplete.txt" >"${tmp}/incomplete-filtered.txt"
mv "${tmp}/incomplete-filtered.txt" "${tmp}/incomplete.txt"
if bash "$check" "${tmp}/incomplete.txt" 0 >"${tmp}/out" 2>"${tmp}/err"; then
  echo 'accepted incomplete query output' >&2
  exit 1
fi
grep -q 'missing //pkg/cmd/cockroach-short:cockroach-short' "${tmp}/err"

for forbidden in \
  '//pkg/ccl:root' \
  '//pkg/ui/distccl:distccl' \
  '//pkg/ui/workspaces/db-console/ccl:bundle' \
  '//pkg/fgdbtest:cluster'; do
  cp "$graph" "${tmp}/forbidden.txt"
  printf '%s\n' "$forbidden" >>"${tmp}/forbidden.txt"
  if bash "$check" "${tmp}/forbidden.txt" 0 >"${tmp}/out" 2>"${tmp}/err"; then
    echo "accepted forbidden dependency $forbidden" >&2
    exit 1
  fi
  grep -q 'forbidden dependency' "${tmp}/err"
done

echo 'default-binary checker tests passed'
