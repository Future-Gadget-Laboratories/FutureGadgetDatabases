> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# Bank invariant test (Porcupine)

## Overview

A test-only workload that moves money between N accounts from several concurrent clients and then checks two things on the recorded history: (1) the history is linearizable against a sequential bank model, and (2) the total balance never changes. Piece 1 runs the workload against in-memory reference banks so the checker itself is proven. It adds no product code and is never linked into the database binary.

## Spec

DB-3 Stage 3 in the FGDb build plan: "Porcupine bank-invariant test under `pkg/fgdbtest/`: linearizable history, sum invariant across kill/restart, partition marked NOT tested". Piece 1 covers the linearizable history and the sum invariant for the reference bank. Kill/restart against a live cluster is a later piece. Partition and disk faults remain `NOT tested`.

## How it works

Each client repeatedly picks a pair of accounts and an amount from a seeded SplitMix64 generator and calls `Transfer`, or calls `ReadAll`. The driver records the call time, return time, input and output of every operation. A transfer that fails for insufficient funds is recorded as `fail` and must leave state unchanged. Any other error is recorded as `unknown` and the model allows both outcomes. An unknown read leaves the state unchanged; failed reads are rejected. The history is then given to the vendored Porcupine checker with a sequential model: state is the balance vector; a transfer moves `amount` from one account to another if the source has enough; a successful read must return exactly the current vector. Separately, every successful read must sum to `N * initial` and contain no negative balance. `totalBalance` multiplies those two values with an overflow check. The conservation sum and the model credit use checked addition. An overflow is an error, or no model successor. Values do not wrap.

## How the tests prove it

`TestBankLinearizableConcurrentTransfers` runs the correct in-memory bank with 5 accounts, 4 clients, and 50 operations each. `CheckHistory` accepts the history and `CheckConservation` accepts every successful read. The history includes an insufficient-funds `fail`, because client 0's first transfer is larger than the whole bank. The same test is part of `go test -race -count=3`.

`TestBankUnknownOutcomeBothBranches` records an `unknown` transfer and then a read. The checker accepts the read that matches the applied transfer and the read that matches the unchanged balances. A read that matches neither is rejected. The model can do that only by keeping both successors.

`TestBankDetectsTornTransfer` drives a bank that debits and withholds the credit. A read in that window drops the total, so conservation fails, and the history is not linearizable. A checker that ignored the missing credit would accept both.

`TestBankDetectsLostUpdate` drives a bank that applies a second debit from the original balance, so the first debit disappears. The following read is not linearizable. One goroutine runs the script, so the failure is the lost update.

`TestStaleReadRejected` is a hand-built history: a successful transfer, then a read that still shows the earlier balances. Linearizability rejects it.

`TestBankRejectsEmptyHistory`, `TestBankRejectsNoReads`, and `TestBankRejectsNoTransfers` return an error containing `cannot run`. An empty history, or a history with no successful read or no successful transfer, does not pass. `TestBankTimeoutIsError` uses a model that waits until the checker cancels. The result is an error (`Unknown`), and the test does not skip.

`TestConfigUpperBounds` accepts each cap through `validate` (accounts 16, clients 8, 64 operations, initial balance 1,048,576, timeout one minute) and rejects each cap+1 through `Run`. The bank records no call on the rejected configs, so `Run` has not started client work. `TestConfigRejected` still rejects values below the minimums.

`TestTotalBalanceOverflow` calls `totalBalance` with 2 accounts of `MaxInt64` each and requires an error. The same helper accepts the capped product, and `overdraft` of that product is the checked total plus one. `TestModelInitRejectsOverflow` builds a model from `MaxInt64` and requires no initial state. `TestConservationSumOverflow` uses a read of `[MaxInt64, MaxInt64, 5]`. Those three non-negative values wrap to 3 in int64, which is also `3 * 1`, so an unchecked sum would accept the read. The conservation check returns an `int64 range` error instead. `TestTransferCreditNoSuccessor` steps a transfer whose destination cannot hold the credit and expects no successor. The input state is unchanged.

`TestSameSeedSameOperationSequence` runs one client twice with seed 42 against a stub bank and requires the same call list. `TestSplitmixIntnStaysInRange` checks that `intn(1)` is 0 and that `intn` of the largest int stays inside the half-open range. `TestSplitmixKnownVector` checks the first outputs for states 0 and 1234567 against the reference `splitmix64.c` values. `TestSplitmixClientStreamsIndependent` checks that client 1 does not start inside client 0's stream.

## External references

- Porcupine linearizability checker: https://github.com/anishathalye/porcupine and https://www.anishathalye.com/testing-distributed-systems-for-linearizability/
- Jepsen bank workload (same invariant, run against real databases): https://github.com/jepsen-io/jepsen and https://jepsen.io/consistency/models/linearizable
- Jepsen bank test source: https://github.com/jepsen-io/jepsen/blob/main/jepsen/src/jepsen/tests/bank.clj
- Knossos linearizability checker: https://github.com/jepsen-io/knossos
- Knossos linearizability search: https://github.com/jepsen-io/knossos/blob/master/src/knossos/linear.clj
- Linearizability: Herlihy and Wing, "Linearizability: A Correctness Condition for Concurrent Objects" (1990), https://cs.brown.edu/~mph/HerlihyW90/p463-herlihy.pdf
- Wing and Gong, "Testing and Verifying Concurrent Objects" (1993), the algorithm family Porcupine implements.
- SplitMix64, the public-domain generator used for test inputs: https://prng.di.unimi.it/splitmix.c (Sebastiano Vigna, 2015).

## Configuration and gating

No settings and no feature gate. The test does not change database behavior.

`Config.validate` accepts accounts from 2 to 16, clients from 1 to 8, operations per client from 1 to 64, an initial balance from 1 to 1,048,576 (`2^20`), and a checker timeout greater than zero up through one minute. A value outside that range returns `bank config: <field> <value>`. `Run` returns that error before it starts a client goroutine. `Model.Init` also returns no initial state for accounts or initial balances below their minimums, or when the total does not fit in int64. The caps are there because Porcupine's search is exponential in the history length (`clients × ops`, at most 512) and in the number of distinct balance vectors. `16 * (1 << 20) + 1`, the largest forced overdraft under those caps, fits in int64.

`totalBalance` multiplies `Initial` by `Accounts` with `bits.Mul64`. `overdraft`, `CheckConservation`, and `Model` initialization use it. A product that does not fit returns an error whose text starts with `bank config`. `addInt64` checks the conservation sum and the model credit before adding. `subInt64` checks the debit. Overflow does not wrap: conservation returns an error, and the model returns no successor.

Each client draws its calls from a local SplitMix64 value seeded from `Config.Seed` and the client id. The constructor takes one generator output as the client's start state, so no client replays another client's stream shifted by a few draws. The same pair always produces the same sequence. The generator is deterministic and non-cryptographic. It only chooses test inputs. The package does not import `math/rand`: that import is what semgrep rule `go.lang.security.audit.crypto.math_random.math-random-used` reports. The package does not import `crypto/rand` either. That source is for secret bytes, it can fail, and it is not a seeded sequence.

## Spec → code → test cross-reference

| Spec requirement | Code | Test |
| --- | --- | --- |
| Concurrent transfers between N accounts | `bank.go` `Run` | `TestBankLinearizableConcurrentTransfers` |
| History is linearizable | `bank.go` `CheckHistory`, `Model` | `TestBankLinearizableConcurrentTransfers`, `TestModelStep*` |
| Operation return time is not before its call time | `bank.go` `guardHistory` | `TestBankRejectsReversedOperationTime` |
| Total balance constant | `bank.go` `CheckConservation` | `TestBankConservationEveryRead` |
| Checker can fail | negative-control banks in `memory_test.go` | `TestBankDetectsTornTransfer`, `TestBankDetectsLostUpdate`, `TestStaleReadRejected` |
| Never vacuously passes | `bank.go` `CheckHistory` | `TestBankRejectsEmptyHistory`, `TestBankRejectsNoReads` |
| Unknown transfer outcomes handled; unknown reads leave state unchanged and failed reads are rejected | `bank.go` `Model`, `stepRead` | `TestBankUnknownOutcomeBothBranches`, `TestBankUnknownReadKeepsState`, `TestModelStepUnknownReadKeepsState` |
| Config caps, and `Run` does not start work when the config is rejected | `bank.go` `validate`, `Run` | `TestConfigUpperBounds`, `TestConfigRejected` |
| Model rejects account and initial values below the minimums | `bank.go` `Model` | `TestModelInitRejectsValuesBelowMinimum` |
| `Initial * Accounts` does not wrap | `bank.go` `totalBalance` | `TestTotalBalanceOverflow`, `TestModelInitRejectsOverflow` |
| Conservation sum does not wrap | `bank.go` `sumBalances` | `TestConservationSumOverflow` |
| Model credit does not wrap | `bank.go` `transferOK` | `TestTransferCreditNoSuccessor` |
| Same seed, same calls | `bank.go` `splitmix64` | `TestSameSeedSameOperationSequence`, `TestSplitmixIntnStaysInRange`, `TestSplitmixKnownVector`, `TestSplitmixClientStreamsIndependent` |

## Test evidence

Go 1.22.2 ran these commands on 2026-12-09 at head `c42a7108`. The module asks for Go 1.21. No test was skipped. `gofmt` and `go vet` were clean. There were 27 tests in `pkg/fgdbtest/invariants/bank` and 6 tests in `pkg/fgdbtest/invariants` at that head.

- `gofmt -l pkg/fgdbtest/invariants/bank` — no output.
- `go vet ./pkg/fgdbtest/invariants/bank/ ./pkg/fgdbtest/invariants/` — exit 0, no findings.
- `go test -count=1 -timeout 120s -v ./pkg/fgdbtest/invariants/bank/` — `ok`. 27 tests, all `PASS`.
- `go test -race -count=3 ./pkg/fgdbtest/invariants/bank/` — `ok`, 1.132s. The same 27 tests, three times, with the race detector.
- `go test -count=1 -timeout 120s -v ./pkg/fgdbtest/invariants/` — `ok`, 0.010s. 6 tests, all `PASS`.
- `go test ./pkg/fgdbtest/invariants/` — `ok`, 0.010s.

For the unknown-read, initial-model-bound, and operation-time fixes, the updated packages contain 31 bank tests and 6 register-invariant tests. Go 1.22.2 ran these checks from the repository root on 2026-12-09:

- `gofmt -l pkg/fgdbtest/invariants/bank/bank.go pkg/fgdbtest/invariants/bank/bank_test.go` — no output.
- `GOCACHE=/tmp/fgdb-go-cache-61 go vet ./pkg/fgdbtest/invariants/...` — exit 0, no findings.
- `GOCACHE=/tmp/fgdb-go-cache-61 go test -race -count=1 ./pkg/fgdbtest/invariants/...` — both packages passed.
- `gitleaks detect --no-git --source <temporary copy of changed files> --redact` — no leaks found.
- `bash fgdb/test/run.sh pr` — could not run: the runner's allowlisted environment omits `GOCACHE`, so Go tried to write to the machine's read-only default build cache.

On the build host at 11:36 AM MT on 2026-12-09, `bazel test //pkg/fgdbtest/invariants/bank:bank_test //pkg/fgdbtest/invariants:invariants_test` passed both targets at head `c42a7108`.

EasyScan at `c42a7108` was scoped to the six files changed from `main`: `docs/fgdb/features/bank-invariant-test.md`, `pkg/fgdbtest/BUILD.bazel`, `pkg/fgdbtest/invariants/bank/BUILD.bazel`, `pkg/fgdbtest/invariants/bank/bank.go`, `pkg/fgdbtest/invariants/bank/bank_test.go`, and `pkg/fgdbtest/invariants/bank/memory_test.go`. It ran Sonar, semgrep, and gitleaks. Sonar reported 0 issues. semgrep reported 0 findings. The earlier semgrep MAJOR `go.lang.security.audit.crypto.math_random.math-random-used` on `bank.go` is gone because `math/rand` was replaced by the local SplitMix64 generator. gitleaks reported 0. The MAJOR+ severity gate passed, and `open_count` is 0.

`staticcheck` was not installed, so it was not run.

GitHub Actions [FGDB checks run 48375842441](https://github.com/Future-Gadget-Laboratories/FutureGadgetDatabases/actions/runs/48375842441) on `c42a7108` (2026-12-09, started 11:36 AM MT) is green for all six jobs: actionlint, ShellCheck, gofmt and go vet, pr tier, fgdb-backup unit and script tests, and the CCL and CSL boundary.

Codex Luna review r1 of `1c3ff8ba` was NEEDS-FIX for bounds, overflow, and Sonar. Those items were fixed in `73f9a09d`. Claude Sonnet 5.5 reviewed `73f9a09d` and approved it, with one low fix landed in `c42a7108`: decorrelated SplitMix64 client streams. The builder check of that fix was OK.

## Limitations and differences

In-memory reference only; no live cluster, no kill/restart, partition and disk faults NOT tested. Porcupine is exponential in the worst case, so a valid config stops at 16 accounts, 8 clients, 64 operations per client, and a one-minute checker timeout. A timeout is a failure.

## Change log

- 2026-12-02: piece 1 (reference bank + checker).
- 2026-12-09: upper bounds, checked int64 arithmetic, and a seeded SplitMix64 generator.
- 2026-12-09: recorded build-host Bazel, EasyScan, and FGDB checks results for `c42a7108`.

## Coding rules check

- **FGDB-NAME-1.** Exported comments start with the name (`Bank`, `Run`, `CheckHistory`, `Model` in `pkg/fgdbtest/invariants/bank/bank.go`). Context parameters are `ctx`. No predeclared identifier is shadowed. The new names are `totalBalance`, `splitmix64`, `maxAccounts`, `maxClients`, `maxOps`, `maxInitial`, and `maxTimeout`.
- **FGDB-SIZE-1.** `Config` carries the bounds (`bank.go` `Config`). `worker.span` takes five parameters. Bound checks, the product, the sum, and the generator step are separate helpers. The literals `transfer`, `cannot run`, `bank config`, and `int64 range` are named constants.
- **FGDB-ERR-1.** Errors are returned or wrapped with `%w` (`clientErr`, `errors.Join` in `Run`, `totalBalance`, `sumBalances`). `totalBalance` uses `bits.Mul64` and returns an error when the product does not fit. `addInt64` and `subInt64` return `int64 range` instead of a wrapped value. `TestTotalBalanceOverflow` and `TestConservationSumOverflow` require those errors. Insufficient funds is `ErrInsufficientFunds`. These are harness errors, so they have no SQLSTATE. This tree uses the standard library, as the rest of `pkg/fgdbtest` does.
- **FGDB-PANIC-1.** A bad model value produces no successor (`stepModel`) instead of a panic. An overflowing model initialization returns no state. The package has no `panic` call. This code is not on a SQL or KV request path.
- **FGDB-RES-1.** `validate` rejects accounts above 16, clients above 8, operations per client above 64, an initial balance above 1,048,576, and a checker timeout above one minute. `TestConfigUpperBounds` covers each cap and each cap+1. `Run` returns the config error before `launch.start`, and the rejected runs leave the bank uncalled. `Run` joins every client goroutine and returns when `ctx` is canceled (`TestRunStopsOnCancel`).
- **FGDB-GATE-1.** Not applicable. The package is test-only and adds no database setting. Behavior of the database binary is unchanged.
- **FGDB-LICENSE-1.** Each new Go file has the Apache-2.0 header. Nothing under `pkg/ccl` is read or imported. No Cockroach Community License (CCL), Cockroach Source License (CSL), or Business Source License (BSL) source was copied. The vendored Porcupine tree is unchanged. The generator step is a Go reimplementation of Sebastiano Vigna's public-domain SplitMix64 (`https://prng.di.unimi.it/splitmix.c`).
- **FGDB-TEST-1.** Tests are `bank_test.go` and `memory_test.go` next to `bank.go`. The bank package is included in all four Go UNIT tiers in `fgdb/test/tiers/`. `//pkg/fgdbtest/invariants/bank:bank_test` is in the `pr_tier` suite. The `go_library` and `go_test` targets set `testonly = True`.
- **FGDB-DOC-1.** This page is the feature doc. The package comment and the exported docs in `bank.go` link to `docs/fgdb/features/bank-invariant-test.md`. The table above maps each requirement to code and a test. The commands and results are in Test evidence. `docs/fgdb/features/README.md` is not on this branch, so no index entry was added.
- **FGDB-SONAR-1.** EasyScan at `c42a7108` covered the six files changed from `main` (Sonar, semgrep, and gitleaks). Sonar reported 0 issues, so the new-issue count against `main` in that scope is 0, and `open_count` is 0. The MAJOR+ severity gate passed. semgrep reported 0 findings. The earlier MAJOR `go.lang.security.audit.crypto.math_random.math-random-used` on `bank.go` is gone because `math/rand` was replaced by the local SplitMix64 generator, which is not `crypto/rand`. gitleaks reported 0. Functions stay small, parameters stay at or below seven, and repeated literals are named. No JavaScript sort was added.
- **FGDB-COMMENT-1.** New comments state the monotonic clock, the forced overdraft, the withheld credit, the stale debit, the resource caps, the checked product, and the SplitMix64 seed mix. No existing comment was removed or rewritten.
