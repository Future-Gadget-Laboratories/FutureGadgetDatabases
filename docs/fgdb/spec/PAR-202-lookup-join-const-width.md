> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# PAR-202 — A lookup join must not narrow a constant to the index column's width

| Field | Value |
| --- | --- |
| Spec id | PAR-202 (part a) |
| Version | v0.1 |
| Spec writer and implementer | claude-opus-5-6 (Claude Code), one agent in one session; see "Cleanroom note" |
| Date | 2026-12-30 |
| Covers | PAR-207 row N-041 (one public v23.2.17 note) |
| Sources consulted | Public v23.2.17 release note (quoted below); black-box runs of FGDb `cockroach-oss` v23.2.15; FGDb's own OSS v23.2.15 tree at `f3f7db12` |
| Not consulted | Any CockroachDB source, diff, PR, issue or commit after v23.2.15; any CCL (Cockroach Community License) or CSL (CockroachDB Software License) code; the upstream fix |

## Public statement (v23.2.17, Bug fixes)

> Fixed a bug that could cause incorrect query results when the optimizer planned a lookup join on an
> index containing a column of type CHAR(N), VARCHAR(N), BIT(N), VARBIT(N), or DECIMAL(M, N), and the
> query held that column constant to a single value (e.g., with an equality filter).

## Terms

- **Limited column:** a column whose type limits the width, precision, or scale of its values.
- **Oversized constant:** a constant that a limited column cannot store exactly. Examples are
  `'abcdef'` for `VARCHAR(3)` and `1.234` for `DECIMAL(10, 2)`.

## Required behavior

B1. An equality filter between a limited column and an oversized constant matches no rows. The join
algorithm and the index used do not change this.

B2. B1 holds for every position of the limited column in the index key.

B3. A left join null-extends an input row whose only candidate matches are excluded by B1.

B4. An oversized constant in a filter does not cause an error, even when it cannot be rounded into
the column type (`123456789012.5` for `DECIMAL(10, 2)`).

B5. A constant that is equal to a stored value still matches it, including a decimal with a different
scale (`1.23000` and `1.23`).

B6. When a computed column's expression narrows its input, a filter on the input column still finds
the row through an index on the computed column.

B7. No change to the SQL surface, on-disk format, or the set of plans that can be chosen.

## Acceptance tests (observable)

Shape S: input `l (k INT PRIMARY KEY)` holds `1`. Table `r` has an `INDEX (x, k)` for each column `x`
below and one row with `k = 1`. The query is
`SELECT … FROM l INNER LOOKUP JOIN r ON r.k = l.k AND r.x = <constant>`.

| Id | Type of x | Stored | Constant | Expected |
|---|---|---|---|---|
| A1 | CHAR(3) | `abc` | `'abcdef'` | no rows |
| A2 | VARCHAR(3) | `abc` | `'abcdef'` | no rows |
| A3 | BIT(3) | `101` | `B'101111'` | no rows |
| A4 | VARBIT(3) | `101` | `B'101111'` | no rows |
| A5 | DECIMAL(10, 2) | `1.23` | `1.234` | no rows |
| A6 | DECIMAL(10, 2) | `1.23` | `123456789012.5` | no rows, no error |
| A7 | VARCHAR(3), `INDEX (k, x)` | `abc` | `'abcdef'` | no rows |
| A8 | VARCHAR(3), `LEFT LOOKUP JOIN` | `abc` | `'abcdef'` | `1, NULL` |
| R1–R5 | the five types above | as above | the stored value | one row |
| R6 | DECIMAL(10, 2) | `1.23` | `1.23000` | one row |
| R7 | STRING | `abc` | `'abc'` / `'abcdef'` | one row / no rows |
| R8 | VARCHAR(3) computed as `s::VARCHAR(3)`, filter on `s` | `s = abcdef` | `'abcdef'` | one row |

A1–A5, A7 and A8 return the stored row on `f3f7db12`, and A6 returns an error. R1–R8 pass on
`f3f7db12` and must keep passing. The tests are in
`pkg/sql/logictest/testdata/logic_test/lookup_join`.

## Cause

When a filter holds an index column to one value, the lookup join projects that value as a column of
its input and uses the column as a lookup key. The filter is then removed, because the lookup
enforces it. The projected column was declared with the index column's type and not the constant's
type. The vectorized engine casts a projected value when its type is not identical to the declared
type. That cast is an explicit cast, so it truncates or rounds. The lookup then used the narrowed
value, and no filter remained to reject the result. The row engine does not add the cast, so it
returned correct results.

## Fix

`ConstraintBuilder.Build` in `pkg/sql/opt/lookupjoin/constraint_builder.go` now declares the
projected column with the constant's own type, which has no width, precision, or scale limit. That is
the type the vectorized engine gives the constant, so it adds no cast.

A key column that is projected from a computed column's expression keeps the index column's type. A
constant derived for a computed column is folded from an expression that the optimizer has already
cast to the column's type, so it is already the stored value (B6).

The same change removes other casts that can alter a constant, such as rounding to `TIMESTAMP(p)` or
`FLOAT4` and trimming trailing spaces for `CHAR(N)`. The acceptance tests do not cover these.

## Known limitation (found while testing PAR-202, out of scope)

An inverted join on a multi-column inverted index declares its constant prefix column in the same way.
With `INVERTED INDEX (v, j)`, `v VARCHAR(3)` and the filter `v = 'abcdef'`, v23.2.15 returns the row
that stores `abc`. The public note covers lookup joins only, so this is a separate follow-up item.

## Cleanroom note

[CLEANROOM.md](../CLEANROOM.md) asks for separate spec writers and implementers when a change
reimplements proprietary behavior. This change corrects code that is already in the OSS v23.2.15 tree,
so one agent did both. Neither step used proprietary source.
