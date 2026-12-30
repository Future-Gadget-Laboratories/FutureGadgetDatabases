> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# PAR-203 — Corrupted table statistics must not crash the process

| Field | Value |
| --- | --- |
| Spec id | PAR-203 |
| Version | v0.1 |
| Role | spec writer (cleanroom spec role; see docs/fgdb/CLEANROOM.md) — Crdb Steward |
| Date | 2026-12-30 |
| Covers | PAR-207 row N-052 (one public v23.2.19 note) |
| Sources consulted | Public v23.2.19 release note (quoted below); FGDb OSS v23.2.15 tree at `f3f7db12` |
| Not consulted | Any CockroachDB source, diff, PR, issue or commit after v23.2.15; any CCL/CSL code; any upstream fix |

## Public statement (v23.2.19, Bug fixes)

> Fixed an issue where corrupted table statistics could cause the CockroachDB process to crash.

## Required behavior

B1. A NULL or non-integer element in `columnIDs` returns an error from
`NewTableStatisticProto`. `DecodeHistogramBuckets` returns an error for missing
histogram data, or a missing column type when buckets need decoding.
`decodeUpperBound` returns an error for a missing type. The existing loader logs
and skips rows whose decoding returns an error.

B2. Valid statistics, including empty histograms, retain their existing decoding
behavior. There is no stored format, protobuf, or cluster version change.

## Acceptance tests (observable)

Unit tests in `pkg/sql/stats` cover the two corruption reproductions, missing
histogram data, a missing upper-bound type, a valid encoded statistic, and an
empty histogram without a column type.

## Reproduction

On the unfixed tree, `TestCorruptStatsNullColumnID` demonstrates a type assertion
panic in `NewTableStatisticProto` for a NULL array element.
`TestCorruptStatsNilHistogramColumnType` demonstrates a nil pointer panic in
`DecodeHistogramBuckets` / `decodeUpperBound` for a bucket with no column type.
These tests exercise the decode functions directly; they do not reproduce a node
crash through background statistics refresh.

## Fix

Validate each column ID before converting it. Reject missing histogram data and
reject a missing column type when there are buckets to decode; also check the
type at the upper-bound decoder. These checks return errors to the existing
statistics loading path, which logs and skips the affected row. Empty histograms
without a column type remain accepted. This change does not add a general panic
recovery mechanism or establish that every possible form of corrupted metadata
is handled.

## Refresh path

`TestCorruptStatsRefreshPath` loads statistics for a table, writes a NULL into
that table's `columnIDs`, and calls `refreshCacheEntry` directly. The test
recovers a panic. On unfixed code, `refreshCacheEntry` panicked with
`interface conversion: tree.Datum is tree.dNull, not *tree.DInt`. After the fix,
the call returned without panicking.

This is not a node-crash test. The background refresh runs `refreshCacheEntry`
in a goroutine that has no recover, so an unrecovered panic there could crash
the process. That goroutine was not run by this test.

## Test status

Unfixed decode tests panicked. After the fix, `//pkg/sql/stats:stats_test`
passed, including the new tests and the existing stats tests.
