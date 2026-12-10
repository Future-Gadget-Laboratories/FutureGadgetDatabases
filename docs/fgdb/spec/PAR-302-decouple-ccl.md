> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# PAR-302: Decouple Apache tests and build targets from CCL

**CCL** means the CockroachDB Community License. **CSL** means the CockroachDB Software License. **BSL** means the Business Source License. This specification describes the observable build boundary for the P2 decoupling change; it does not describe or reproduce CCL implementation details.

## Behavior

Apache Go libraries, tests, generators, linters, and Bazel targets outside the CCL and generated-catalog boundaries must not import or depend on `pkg/ccl` or `pkg/ui/distccl`. CCL-only test and roachtest coverage is removed or documented until the corresponding feature is independently rebuilt. OSS tests that do not exercise those features remain available and retain their unrelated assertions. Review restored `TestAddDropEnumValues` without the two PL/pgSQL cases, tenant KV tests, local-KV trace coverage, tenant capabilities, and tenant cluster flow as Apache coverage.

This worktree completes **P2 Part A and Part B**: Apache Go libraries/tests and roachtests, generator inputs and routes, lint passes, and Bazel visibility. CCL-only generated logic-test suites and test-specific routes are removed and tracked in `docs/fgdb/ccl-test-coverage.md`.

The P2 Part A changes do not change product behavior or the shipped OSS binary. Removed workload registrations leave workloads that require CCL unavailable in the OSS workload command.

The sibling specification is `docs/fgdb/spec/PAR-300-enterprise-default.md`.

## Acceptance cases

| Case | Observable result | How tests prove it |
| --- | --- | --- |
| ACC-1 | Apache Go libraries and tests outside the excluded directories contain no CCL imports or enterprise test-enable calls. | Search the changed Go paths with `git grep`; the Bazel host compiles each changed Go test target and `//pkg/cli:cli_test`. |
| ACC-2 | Apache BUILD targets, generator templates, and dev test routes do not depend on CCL logic-test directories. | Inspect the changed BUILD files and generator/dev code; regenerate with `./dev generate bazel` and `./dev generate go`. |
| ACC-3 | Generator source does not create CCL-only logic-test suites, add CCL suite tags, or include CCL-only cgo targets; non-CCL suite target names remain available. | Review generator tests and source; regenerate the test catalogs and build the generator targets on the Bazel host. |
| ACC-4 | Lint passes do not register CCL-only function names; `sctestgen` has no CCL header flag; generated-file target queries omit CCL schemachanger and distccl entries. | Search lint and generator sources; run `./dev generate bazel --mirror` and inspect generated catalogs. |
| ACC-5 | Generic Apache test assertions remain, while removed CCL-only behavior is recorded with an FGDb follow-up in `docs/fgdb/ccl-test-coverage.md`. | Review retained and restored tests and the coverage table; the Bazel host runs surviving focused tests, including restored tenant and enum tests. |
| ACC-6 | Roachtest registration no longer references the removed CDC, cluster-to-cluster, or mixed-version CDC files. | Inspect `pkg/cmd/roachtest/tests/registry.go` and its BUILD target; the Bazel host compiles the roachtest package. |
| ACC-7 | The full P2 boundary contains no unintended Apache-to-CCL dependency. | Run the repository-wide acceptance `git grep` and all three regeneration commands above; inspect the diff before merging. |

## References

- [Go command documentation](https://go.dev/doc/cmd) covers Go formatting and test commands.
- [rules_go core rules](https://github.com/bazel-contrib/rules_go/blob/master/docs/go/core/rules.md) documents `go_library`, `go_test`, `srcs`, and `deps`.
- [Bazel common definitions](https://bazel.build/reference/be/common-definitions) describes common BUILD attributes, including `deps`.

## Test evidence for this worktree

The builder formats every changed Go file and checks `git diff --check`. Bazel builds and test execution are deferred to the executor; the Bazel host verifies the changed package targets and `//pkg/cli:cli_test`, then runs `./dev generate bazel`, `./dev generate go`, and `./dev generate bazel --mirror`. Test removals, restored tests, test-route removals, and generator capability changes are itemized in `docs/fgdb/ccl-test-coverage.md`.
