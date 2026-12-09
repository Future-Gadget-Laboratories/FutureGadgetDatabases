> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# PAR-301 — FGDb is the default binary

**Status:** implementation specification for P1. This work depends on P1a, which updates the shared artifact verifier to accept `FGDb` and `OSS`; P1 does not change that verifier or any workflow.

`docs/fgdb/spec/PAR-300` is the program specification expected in the sibling documentation change. This specification defines the P1 launcher, build, metadata, and clean distribution behavior.

## Behavior

`//pkg/cmd/fgdb:fgdb` is the primary full binary. It links the OSS DB Console bundle and the FGDb feature registration package. `//pkg/cmd/cockroach:cockroach` and `//pkg/cmd/cockroach-oss:cockroach-oss` remain separately linked legacy entry points for tooling and packaged names; each is equivalent to the FGDb full binary. The `cockroach-short` entry point links the same FGDb registrations and CLI, without a UI bundle.

All four binaries exclude `pkg/ccl`, `pkg/ui/distccl`, the DB Console CCL workspace, and `pkg/fgdbtest`. The release target and packaged `cockroach` filename remain available. `./dev build` and `./dev build fgdb` build the primary binary, stage it at `bin/fgdb`, and refresh the workspace `./cockroach` compatibility path. Explicit `cockroach`, `oss`/`cockroach-oss`, and `short` targets remain supported.

The binary metadata `Distribution` changes to `FGDb`. The `Tag`, `ServerVersion`, `version --build-tag`, and `LicenseType` behavior does not change. This distribution value is visible in `version`, SQL `version()`, logs, node status, diagnostics/usage reports, and crash-report fields. The diagnostics report includes `Environment.Build.Distribution=FGDb`. The Apache DB Console continues to use `LicenseType=OSS` and its `OSS` license strings; its node list displays the raw distribution and can therefore show an `OSS`/`FGDb` mixed cluster during a rolling rollout. Telemetry routing and enablement continue to follow their existing settings and channel rules.

The CLI root usage name and generated completion names follow the invoked executable: `fgdb` for `fgdb`, and `cockroach` for the legacy `cockroach` and `cockroach-oss` names.

## Acceptance cases

| Case | Acceptance | Evidence |
| --- | --- | --- |
| ACC-1 | `fgdb`, `cockroach`, `cockroach-oss`, and `cockroach-short` report exactly `Distribution: FGDb`; version tag fields remain unchanged. | Bazel runner builds all four binaries and checks exact version output; `pkg/fgdb/fgdbmain` unit test checks short and long metadata. |
| ACC-2 | All four configured Bazel dependency graphs exclude the CCL, CCL UI, DB Console CCL, and test harness labels. Missing targets, empty input, and query failure fail closed. | Four `disallowed_imports_test` rules; `build/fgdb/check-default-binary-is-fgdb_test.sh` checks pass, query failure, empty/incomplete graphs, and each forbidden label. |
| ACC-3 | The full binary serves SQL and `/bundle.js`; `cockroach-short` serves the no-UI page. The public role-audit setting registers once with default `false`. | Bazel runner smoke checks, settings genrule outputs, and the existing role-audit integration test. |
| ACC-4 | A generated diagnostics report sent to a local test endpoint carries `FGDb`, while update/license reporting remains `OSS`. | `TestCheckVersion/diagnostics-build-distribution` and its adjacent update-check assertions. No external endpoint is contacted. |
| ACC-5 | Bare `./dev build` and `./dev build fgdb` target `fgdb`, stage `bin/fgdb`, and refresh `./cockroach`; explicit aliases remain available. UI linked-package checks include `fgdb`, and E2E launches the just-built artifact. | `pkg/cmd/dev` datadriven build tests and `dev` E2E command implementation. |
| ACC-6 | Root and subcommand help and completion output use `fgdb` or `cockroach` according to the invocation. Default completion files use that same name. | `pkg/cli` `TestExecutableNames`. |
| ACC-7 | A rolling upgrade from the pinned OSS release to the P1 binary preserves version/build-tag compatibility. | Build-runner rolling-upgrade evidence; the shared harness retains acceptance of both `OSS` and `FGDb`. |

## Implementation map

- `pkg/cmd/fgdb`, `pkg/fgdb/fgdbmain`, and `pkg/fgdb/all` define the entry point and binary-level registration point.
- `pkg/cmd/cockroach`, `pkg/cmd/cockroach-oss`, and `pkg/cmd/cockroach-short` preserve the legacy entry points without linking CCL code.
- `pkg/cmd/dev` selects and stages the primary artifact and passes it to UI E2E tests.
- `pkg/build/info.go` owns distribution metadata; diagnostics tests verify report behavior.
- `pkg/cmd/*/BUILD.bazel` owns the import guards; the shell checker inspects configured `cquery deps` output.

## References

- [PAR-300 program specification](PAR-300-fgdb-program.md) (sibling documentation change)
- [PostgreSQL information functions reference](https://www.postgresql.org/docs/current/functions-info.html)
- [Go command documentation](https://go.dev/doc/cmd)
- [Cobra completion documentation](https://cobra.dev/docs/how-to-guides/shell-completion/)
- [FGDb architecture: build](../architecture/build.md)

## Validation status

The P1 implementation runs local formatting, shell lint, shell tests, and light Go checks where generated dependencies permit. Bazel binary, settings, import-graph, UI, role-audit integration, and rolling-upgrade acceptance are assigned to the authorized build runner.
