> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# PAR-202 (part b) — Lookup joins over computed index columns must respect type identity and composite sensitivity

| Field | Value |
| --- | --- |
| Spec id | PAR-202 (part b) |
| Version | v0.1 |
| Role | spec writer (cleanroom spec role; see docs/fgdb/CLEANROOM.md) — Crdb Steward |
| Date | 2026-12-30 |
| Covers | PAR-207 rows N-005 and N-006 (two public v23.2.16 notes) |
| Sources consulted | Public v23.2.16 release notes (quoted below); FGDb OSS v23.2.15 tree at `f3f7db12` |
| Not consulted | Any CockroachDB source, diff, PR, issue or commit after v23.2.15; any CCL/CSL code; any upstream fix |

## Public statements (v23.2.16, Bug fixes)

> **N-005:** Fixed a bug that could lead to incorrect results in rare cases. The bug requires a `JOIN`
> between two tables, with an equality between columns with equivalent, but not identical types (e.g.,
> `OID` and `REGCLASS`). In addition, the `JOIN` must lookup an index that includes a computed column
> that references one of the equivalent columns. This bug has existed since before v23.1.

> **N-006:** Fixed a bug that could lead to incorrect results in rare cases. The bug requires a lookup
> join into a table with a computed index column, where the computed column expression is composite
> sensitive. A composite sensitive expression can compare differently if supplied non-identical, but
> equivalent input values (e.g. `2.0::DECIMAL` vs `2.00::DECIMAL`). This bug has existed since before
> v23.1.

## Required behavior

B1. A join between two tables on an equality between columns of equivalent but non-identical types
(such as `OID` and `REGCLASS`) returns the exact same rows regardless of whether the optimizer uses
a lookup join into an index containing a computed column referencing one of the join columns, a hash
join, or a merge join.

B2. A lookup join into a table with an indexed computed column whose expression is composite-sensitive
(e.g., `d::STRING` over `DECIMAL`, or `f::STRING` over `FLOAT`, where logically equal values such as
`2.0::DECIMAL` and `2.00::DECIMAL` or `-0.0::FLOAT` and `0.0::FLOAT` yield different computed values)
must not synthesize a lookup key by substituting the outer join column into that computed expression,
and must return all logically matching rows.

B3. Control: a lookup join into an indexed computed column whose expression is NOT composite-sensitive
and whose referenced join columns have identical types (e.g., `INT` joined to `INT` with `c INT NOT NULL AS (b + 1) STORED`) continues to synthesize the computed-column lookup key as before.

## Acceptance tests (observable)

- **A1 (N-005, OID vs REGCLASS):** `CREATE TABLE l (o OID PRIMARY KEY)`; `CREATE TABLE r (rc REGCLASS PRIMARY KEY, s STRING NOT NULL AS (rc::STRING) STORED, INDEX (s, rc))` (v23.2.15 rejects `rc::STRING`; see Reproduction below, which uses `rc::OID::STRING`). Insert a matching table OID / REGCLASS pair; `SELECT l.o, r.rc FROM l INNER LOOKUP JOIN r@r_s_rc_idx ON l.o = r.rc` returns the matching row (identical to hash join).
- **A2 (N-006, DECIMAL composite-sensitive):** `CREATE TABLE l (d DECIMAL PRIMARY KEY)`; `CREATE TABLE r (d DECIMAL PRIMARY KEY, s STRING NOT NULL AS (d::STRING) STORED, INDEX (s, d))`. Insert `2.0` into `l` and `2.00` into `r`; `SELECT l.d, r.d FROM l INNER LOOKUP JOIN r@r_s_d_idx ON l.d = r.d` returns `(2.0, 2.00)` (identical to hash join).
- **A3 (N-006, FLOAT composite-sensitive):** Same shape with `FLOAT8`, `-0.0` in `l` and `0.0` in `r`.
- **R1 (Control):** `INT` = `INT` with `c INT NOT NULL AS (b + 1) STORED` still synthesizes a lookup join key on `c` in `pkg/sql/opt/lookupjoin` unit tests.



## Reproduction on `f3f7db12` (unfixed)

The tests are appended to `pkg/sql/logictest/testdata/logic_test/lookup_join`.

- **A2 (N-006, DECIMAL):** reproduced. The lookup join returns no rows for `2.0` joined to `2.00`.
  The hash join returns `2.0  2.00`. `EXPLAIN` shows the lookup join uses the computed column:
  `equality: (s_eq, d) = (s, d)`.
- **A3 (N-006, FLOAT):** reproduced, with one change to the schema. A stored computed column cannot
  use `f::STRING`, because `float::string` is context-dependent and v23.2.15 rejects it with
  `0A000`. The test uses `f::DECIMAL::STRING` instead, which is still composite-sensitive:
  `-0.0::DECIMAL::STRING` is `-0` and `0.0::DECIMAL::STRING` is `0`. The lookup join returns no
  rows for `-0.0` joined to `0.0`. The hash join returns `-0  0`.
- **A1 (N-005, OID vs REGCLASS):** not reproduced with the schemas v23.2.15 accepts. A stored or
  virtual computed column cannot use `rc::STRING`, because `regclass::string` is
  context-dependent and is rejected with `0A000`. With `rc::OID::STRING`, the lookup join and the
  hash join both return the matching row. `EXPLAIN` shows that the lookup join does derive the
  computed key: `equality: (s_eq, o) = (s, rc)`. The derived value is the same on both sides,
  because the cast to `OID` removes the difference between the two types before the conversion to
  a string. The same held when the index contained only the computed column. This case stays in the
  tests as a guard.

Both failures happen on the vectorized engine (`local`) and with vectorization off
(`local-vec-off`): 194 statements, 2 failures in each configuration.

## Cause

`ConstraintBuilder.Build` in `pkg/sql/opt/lookupjoin/constraint_builder.go` can use a computed
index column as a lookup key. It takes the computed column's expression and replaces each column of
the lookup table with the input column that the join equates to it (`RemapCols`). It then projects
that expression from the input and looks up the projected value.

This is only correct when the expression gives the same result for the input value and for the
stored value. Join equality is logical equality. `2.0` equals `2.00`, but `'2.0'` does not equal
`'2.00'`. The lookup then searches for a key that the index does not contain, and the join misses
the row. The same happens for `-0.0` and `0.0`.

## Chesterton's fence

The repository history starts at the import of v23.2.15, so it does not show why this code was
written. The reason comes from the code itself. Deriving a computed key lets a lookup join use an
index whose first column is computed, when the query constrains only the columns that the computed
expression reads. The derivation is valid when the expression depends only on the logical value of
its inputs, for example `b + 1` over `INT`. Other optimizer code already uses
`memo.CanBeCompositeSensitive` to decide when an expression cannot safely be evaluated on a
different but logically equal column. The computed-column derivation in `Build` does not make that
check.

What must keep working: lookups into hash-sharded indexes. Their first column is a computed shard
column, so joins, uniqueness checks and foreign key checks can only look them up with a derived key.
The shard expression reads its inputs through `crdb_internal.datums_to_bytes`, which is marked
composite-insensitive because equal values have the same key encoding. The composite check therefore
allows a hash-sharded index on a `DECIMAL` or `FLOAT` column.

## Fix

The change is in `pkg/sql/opt/lookupjoin/constraint_builder.go`. `ConstraintBuilder.Build` now
derives a computed lookup key only when both of these are true:

1. **The expression is not composite-sensitive (N-006).** `findComputedColJoinEquality` returns no
   expression when `memo.CanBeCompositeSensitive` is true. This covers `DECIMAL`, `FLOAT`, collated
   strings and JSON, and arrays and tuples that contain them. Expressions such as `d + 1` over
   `DECIMAL` give equal results for equal inputs, so they still derive a key.
2. **The joined columns have identical types (N-005, hardening).** Only equality pairs with identical
   types can be used to remap the expression. `CustomFuncs.CanRemapCols` in the `norm` package uses
   the same rule. N-005 was not reproduced on v23.2.15, so this part follows the public note and does
   not fix a failure seen here.

When no key is derived, the equality on the join column itself can still be used for the lookup if
the index allows it. Otherwise the optimizer uses another index or another join type.

### Changes to the acceptance tests

A1, A2 and A3 as first written cannot be met together with B2. They force a lookup join into an index
that starts with the computed column. The only possible lookup key for that index is the derived key
that B2 forbids. After the fix, that hint returns the error
`could not produce a query plan conforming to the LOOKUP JOIN hint`. The tests now check:

- the hinted join into the index that starts with the computed column returns that error;
- the hinted lookup join into an index on `(join column, computed column)` returns the matching row;
- the join with the first index forced, but no join hint, returns the matching row;
- the hash join returns the matching row, as before.

The second query is a regression test that does not depend on cost. Before the fix, the derived key
was added as the second lookup column, so the lookup should miss the row.

### Test status

Runs on Lithium, branch `fgdb/par-202-lookup-join-computed-idx`, with the fix applied.

Before the fix, the committed `lookup_join` file stops at its first expected hint error, so it
reports 186 statements and 1 failure on both `local` and `local-vec-off` (the hinted join into the
index that starts with the computed column succeeds instead of returning the error). A diagnostic
copy that turns those expected errors into queries runs to the end and reports 207 statements and
5 failures on both configurations: the lookup joins return no rows where the hash joins return the
matching row. The earlier clean test file, before the hint-error checks were added, reported
194 statements and 2 failures (the DECIMAL and FLOAT cases).

After the fix, `lookup_join` passes with 207 statements and 0 failures on both `local` and
`local-vec-off`. The optimizer suites pass, 6 of 6 targets: `lookupjoin` (including the `computed`
cases), `xform`, `execbuilder`, `opt`, `memo` and `norm`. The nearby logic tests pass too: `lookup_join_local` and `lookup_join_spans` on
`local`, and `lookup_join_spans` on `fakedist` (0 failures).

| Test | Before the fix | After the fix |
| --- | --- | --- |
| `lookup_join`: hinted lookup into (d, s), (f, s) and the collated (c, s) | fails, no rows (diagnostic copy) | passes |
| `lookup_join`: hinted lookup into (s, d), (s, f) and (s, rc) returns the hint error | fails, no error | passes |
| `lookup_join`: OID / REGCLASS lookup into (rc, s) | passes | passes |
| `lookup_join`: controls, INT with b + 1 and DECIMAL with d + 1 | passes | passes |
| `lookupjoin` `computed`: decimal, float, collated string, array and JSON cases | not rerun on unfixed code | passes |
| `lookupjoin` `computed`: OID / REGCLASS and INT4 / INT8 cases | not rerun on unfixed code | passes |
| `lookupjoin` `computed`: controls, DECIMAL with x + 10 and INT with x::STRING | passes | passes |

### Effects and limits

- **Plan changes.** Joins on equivalent but non-identical types, such as `INT4` with `INT8` or
  `VARCHAR(10)` with `STRING`, no longer derive a computed key. This includes foreign key checks and
  joins into a hash-sharded index when the two column types differ. Those queries can become slower,
  and a `LOOKUP JOIN` hint on them can now return an error. Results do not change.
- **Conservative check.** `memo.CanBeCompositeSensitive` reports some safe expressions as sensitive,
  such as `d::FLOAT` over `DECIMAL`. Those lose the derived key too.
- **Intervals are not covered.** `INTERVAL` values such as `1 mon` and `30 days` compare equal, but
  `CanHaveCompositeKeyEncoding` does not treat `INTERVAL` as composite. This is a separate, existing
  limit of the shared helper and is not changed here.
- **Impact.** This changes planning only. It does not change stored data, encodings or cluster
  versions.
