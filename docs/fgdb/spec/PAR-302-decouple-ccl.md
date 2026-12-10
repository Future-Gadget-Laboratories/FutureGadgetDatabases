> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# PAR-302: Decouple Apache tests and build targets from CCL

**CCL** means the CockroachDB Community License. **CSL** means the CockroachDB Software License. **BSL** means the Business Source License. This specification describes the observable build boundary for the P2 decoupling change; it does not describe or reproduce CCL implementation details.

## Behavior

Apache Go libraries, tests, generators, linters, and Bazel targets outside the CCL and generated-catalog boundaries must not import or depend on `pkg/ccl` or `pkg/ui/distccl`. CCL-only test and roachtest coverage is removed or documented until the corresponding feature is independently rebuilt. OSS tests that do not exercise those features remain available and retain their unrelated assertions.

The scope of this worktree is **P2 Part A**: Apache Go libraries/tests and roachtests. The generator and lint-pass cleanup is P2 Part B and remains necessary before the complete P2 acceptance state is reached.

The P2 Part A changes do not change product behavior or the shipped OSS binary. Removed workload registrations leave workloads that require CCL unavailable in the OSS workload command.

The sibling specification is `docs/fgdb/spec/PAR-300-enterprise-default.md`.

## Acceptance cases

| Case | Observable result | How tests prove it |
| --- | --- | --- |
| ACC-1 | Part A Go sources outside the excluded CCL directories contain no `pkg/ccl` imports or enterprise test-enable calls. | Search the Part A Go paths with `git grep`; Bazel host compiles each changed Go test target. |
| ACC-2 | Part A Bazel targets no longer list CCL Go dependencies. | Inspect the changed BUILD files; Bazel host builds the changed targets and `//pkg/cli:cli_test`. |
| ACC-3 | Generic Apache test assertions remain, while CCL-only behavior is recorded with a follow-up in `docs/fgdb/ccl-test-coverage.md`. | Review the retained test code and the coverage table; run surviving focused tests when the Bazel host is available. |
| ACC-4 | Roachtest registration no longer references the removed CDC, cluster-to-cluster, or mixed-version CDC files. | Inspect `pkg/cmd/roachtest/tests/registry.go` and its BUILD target; the Bazel host compiles the roachtest package. |
| ACC-5 | The full P2 boundary contains no unintended Apache-to-CCL dependency after Part B is complete. | Run the repository-wide acceptance `git grep` and `./dev generate bazel`; Part B owns generator and lint references. |

## References

- [Go command documentation](https://go.dev/doc/cmd) covers Go formatting and test commands.
- [rules_go core rules](https://github.com/bazel-contrib/rules_go/blob/master/docs/go/core/rules.md) documents `go_library`, `go_test`, `srcs`, and `deps`.
- [Bazel common definitions](https://bazel.build/reference/be/common-definitions) describes common BUILD attributes, including `deps`.

## Test evidence for this worktree

The builder formatted every changed Go file and checked `git diff --check`. Go package builds and tests are not run in this offline worktree; the Bazel host verifies the Part A package targets and `//pkg/cli:cli_test`. Test removals and reductions are itemized in `docs/fgdb/ccl-test-coverage.md`.
