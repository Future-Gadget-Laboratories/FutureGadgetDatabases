> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# Bank invariant test (Porcupine)

## Overview

A test-only workload that moves money between N accounts from several concurrent clients and then checks two things on the recorded history: (1) the history is linearizable against a sequential bank model, and (2) the total balance never changes. Piece 1 runs the workload against in-memory reference banks so the checker itself is proven. It adds no product code and is never linked into the database binary.

## Spec

DB-3 Stage 3 in the FGDb build plan: "Porcupine bank-invariant test under `pkg/fgdbtest/`: linearizable history, sum invariant across kill/restart, partition marked NOT tested". Piece 1 covers the linearizable history and the sum invariant for the reference bank. Kill/restart against a live cluster is a later piece. Partition and disk faults remain `NOT tested`.

## How it works

Each client repeatedly picks a random pair of accounts and an amount and calls `Transfer`, or calls `ReadAll`. The driver records the call time, return time, input and output of every operation. A transfer that fails for insufficient funds is recorded as `fail` and must leave state unchanged. Any other error is recorded as `unknown` and the model allows both outcomes. The history is then given to the vendored Porcupine checker with a sequential model: state is the balance vector; a transfer moves `amount` from one account to another if the source has enough; a read must return exactly the current vector. Separately, every successful read must sum to `N * initial` and contain no negative balance.

## External references

- Porcupine linearizability checker: https://github.com/anishathalye/porcupine and https://www.anishathalye.com/testing-distributed-systems-for-linearizability/
- Jepsen bank workload (same invariant, run against real databases): https://github.com/jepsen-io/jepsen and https://jepsen.io/consistency/models/linearizable
- Knossos linearizability checker: https://github.com/jepsen-io/knossos
- Linearizability: Herlihy and Wing, "Linearizability: A Correctness Condition for Concurrent Objects" (1990), https://cs.brown.edu/~mph/HerlihyW90/p463-herlihy.pdf
- Wing and Gong, "Testing and Verifying Concurrent Objects" (1993), the algorithm family Porcupine implements.

## Configuration and gating

No settings and no feature gate. The test does not change database behavior.

## Spec → code → test cross-reference

| Spec requirement | Code | Test |
| --- | --- | --- |
| Concurrent transfers between N accounts | `bank.go` `Run` | `TestBankLinearizableConcurrentTransfers` |
| History is linearizable | `bank.go` `CheckHistory`, `Model` | `TestBankLinearizableConcurrentTransfers`, `TestModelStep*` |
| Total balance constant | `bank.go` `CheckConservation` | `TestBankConservationEveryRead` |
| Checker can fail | negative-control banks in `memory_test.go` | `TestBankDetectsTornTransfer`, `TestBankDetectsLostUpdate`, `TestStaleReadRejected` |
| Never vacuously passes | `bank.go` `CheckHistory` | `TestBankRejectsEmptyHistory`, `TestBankRejectsNoReads` |
| Unknown outcomes handled | `bank.go` `Model` | `TestBankUnknownOutcomeBothBranches` |

## Test evidence

Go 1.22.2 ran these commands on 2026-12-02. The module asks for Go 1.21. No test was skipped.

- `gofmt -l pkg/fgdbtest/invariants/bank` — no output.
- `go vet ./pkg/fgdbtest/invariants/bank/` — exit 0, no findings.
- `go vet ./pkg/fgdbtest/invariants/` — exit 0, no findings.
- `go test -count=1 -timeout 120s ./pkg/fgdbtest/invariants/bank/` — `ok`, 0.043s. 18 tests.
- `go test -race -count=3 -timeout 180s ./pkg/fgdbtest/invariants/bank/` — `ok`, 5.395s. The same 18 tests, three times, with the race detector.
- `go test -count=1 -timeout 120s ./pkg/fgdbtest/invariants/` — `ok`, 0.066s. 6 tests.

`bazel test //pkg/fgdbtest/invariants/bank:bank_test` was not run. A Sonar scan was not run. `staticcheck` was not installed, so it was not run.

## Limitations and differences

In-memory reference only; no live cluster, no kill/restart, partition and disk faults NOT tested. Porcupine is exponential in the worst case, so op counts are bounded and a timeout is a failure.

## Change log

- 2026-12-02: piece 1 (reference bank + checker).

## Coding rules check

- **FGDB-NAME-1.** Exported comments start with the name (`Bank`, `Run`, `CheckHistory`, `Model` in `pkg/fgdbtest/invariants/bank/bank.go`). Context parameters are `ctx`. No predeclared identifier is shadowed.
- **FGDB-SIZE-1.** `Config` carries the bounds (`bank.go` `Config`). `worker.span` takes five parameters. The literals `transfer`, `cannot run`, and `bank config` are named constants.
- **FGDB-ERR-1.** Errors are returned or wrapped with `%w` (`clientErr`, `errors.Join` in `Run`). Insufficient funds is `ErrInsufficientFunds`. These are harness errors, so they have no SQLSTATE. This tree uses the standard library, as the rest of `pkg/fgdbtest` does.
- **FGDB-PANIC-1.** A bad model value produces no successor (`stepModel`) instead of a panic. The package has no `panic` call. This code is not on a SQL or KV request path.
- **FGDB-RES-1.** `Config` bounds accounts, clients, operations, and the checker timeout. `Run` joins every client goroutine and returns when `ctx` is canceled (`TestRunStopsOnCancel`).
- **FGDB-GATE-1.** Not applicable. The package is test-only and adds no database setting. Behavior of the database binary is unchanged.
- **FGDB-LICENSE-1.** Each new Go file has the Apache-2.0 header. Nothing under `pkg/ccl` is read or imported. No Cockroach Community License (CCL), Cockroach Source License (CSL), or Business Source License (BSL) source was copied. The vendored Porcupine tree is unchanged.
- **FGDB-TEST-1.** Tests are `bank_test.go` and `memory_test.go` next to `bank.go`. `//pkg/fgdbtest/invariants/bank:bank_test` is in the `pr_tier` suite. The `go_library` and `go_test` targets set `testonly = True`.
- **FGDB-DOC-1.** This page is the feature doc. The package comment and the exported docs in `bank.go` link to `docs/fgdb/features/bank-invariant-test.md`. The table above maps each requirement to code and a test. The commands and results are in Test evidence.
- **FGDB-SONAR-1.** A Sonar scan was not run for this change, so a new-issue count against `main` is not claimed here. Functions stay small, parameters stay at or below seven, and repeated literals are named so the gate has nothing new to flag. No JavaScript sort was added.
- **FGDB-COMMENT-1.** New comments state the monotonic clock, the forced overdraft, the withheld credit, and the stale debit. No existing comment was removed or rewritten.
