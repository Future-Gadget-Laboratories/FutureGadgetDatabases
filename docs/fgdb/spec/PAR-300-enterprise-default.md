> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# PAR-300: FGDb by default

## Summary

CCL means the CockroachDB Community License. This program makes FGDb the default product identity and build, sets safe defaults for diagnostics and role audit logging, and creates a cleanroom path for capabilities that need FGDb replacements. It records target behavior and delivery gates; it does not authorize copying proprietary implementation. The current `cockroach-oss` artifact remains the release baseline until the binary phase is complete. Until PQ and P3 deliver their changes, current v23.2.15 `cockroach-oss` behavior and defaults remain as documented in [operations.md](../operations.md) and [PAR-210](PAR-210-role-audit-log.md).

## Decisions

1. **Target behavior (delivered in PQ, with removal in PX):** CCL code will be retained temporarily as a quarantined reference, byte-for-byte with its license file and headers. Quarantine will be outside all builds, generated targets, lint, Sonar and coverage. A later spec pass may read it to write behavior-only specifications. Builders do not read quarantine. It will leave the public repository before the project becomes Apache-only. Until PQ, no quarantine move has occurred.
2. FGDb becomes the default build (OSS plus FGDb features). `cockroach` and `cockroach-oss` remain legacy tooling aliases. A validation must identify the resulting binary as FGDb and prove that it links no CCL code.
3. **Target behavior (delivered in P3):** Role audit logging will default to the `light` level. Operators will be able to choose `off`, `light` or `full` with `fgdb.role_audit_log.level`. The exact `light` event set is assigned to the [PAR-210 follow-up](PAR-210-role-audit-log.md). Until P3, the current setting and defaults remain as documented in [PAR-210](PAR-210-role-audit-log.md).
4. **Target behavior (delivered in P3):** Update checks will use Future Gadget Laboratories GitHub Releases. Diagnostics reporting and crash reports will default off and have no default endpoint until FGL operates its own. Until P3, current diagnostics defaults remain as documented in [operations.md](../operations.md).
5. SQL proxy, tenant cost control, physical cluster replication (PCR), logical data replication (LDR), GSSAPI/Kerberos login, telemetry logging and the console node map remain product gaps with a planned FGDb rebuild, designed to be more robust and secure.
6. The final license phase makes LICENSE and NOTICE Apache-only and removes `licenses/CCL.txt`, after quarantine has left the public repository.
7. **Target behavior (delivered in P3):** FGDb will remove the Apache-side license checks and the license throttle so no feature depends on a license key. Until P3, see [operations.md](../operations.md#license-enforcer) for current license behavior.

`pgcrypto` ciphers remain default-off while the decision is open; see [PAR-005](PAR-005-pgcrypto.md).

The phase labels intentionally skip P5 and P6: quarantine exclusion work associated with P5 is folded into PQ, and phone-home and role-audit policy work associated with P6 is folded into P3.

## Phase order and acceptance criteria

The order is binding. A phase is complete only when its listed acceptance checks pass and its evidence is recorded.

| Phase | Acceptance criteria | Check or evidence |
| --- | --- | --- |
| P0 — docs and spec skeleton | This program decision record, retirement inventory, cleanroom spec template and parity rows are linked and internally consistent. | Markdown relative-link check; review of the decision and inventory tables. |
| P1 — FGDb default binary | FGDb is the default build identity; legacy command names remain usable; the shipped binary reports FGDb and contains no CCL code. | Version output test; no-CCL CI guard; build/alias checks. |
| P2 — Apache boundary decoupling | Apache tests, BUILD targets and generators do not depend on CCL packages. | `disallowed_imports` tests and repository boundary checks. |
| PQ — quarantine move | CCL material is moved byte-for-byte with license files and headers into an excluded quarantine; all build, generator, lint, Sonar and coverage paths exclude it. | Hash/notice preservation review; build and tooling exclusion checks. |
| P3 — defaults and policy | Apache-side license checks and the license throttle are removed so no feature depends on a license key; update checks, diagnostics/crash reporting, and role audit defaults follow Decisions 3–4, Phone-home policy, and Role audit levels; role audit level is configurable with `light` as default. | Focused behavior tests for settings, defaults, and disabled reporting. Source review to verify that no license-key checks or throttle paths remain. Cluster tests without a license key. |
| S — spec pass | Each assigned feature has a behavior-only spec based on public sources and, for permitted spec writers, quarantined reference; a different reviewer records a leakage verdict. | Spec acceptance cases and completed leakage-review fields. |
| P4 — cleanroom replacements | Approved specs are implemented independently and their acceptance cases pass; no proprietary implementation or expression is used. | Feature conformance tests, cleanroom provenance review and boundary checks. |
| P7 — docs and branding | User-facing product/build naming and feature docs describe the delivered behavior and supported aliases. | Docs link check, settings docs regeneration, version/output and documentation review. |
| PX — quarantine leaves public repo | Quarantine and its retained reference license material are removed from the public repository. | Repository tree and history review for quarantine removal; build and boundary checks. |
| P8 — Apache-only license files | LICENSE and NOTICE state the Apache-only distribution and `licenses/CCL.txt` is absent. | License-file audit and repository-wide license check. |

## Quarantine rules

When PQ is delivered, the quarantine will be a temporary, byte-preserving reference outside product and developer tooling. It will be excluded from builds, nested module discovery, Bazel, Gazelle, lint, Sonar and coverage. Only the separately assigned spec pass may read it. A spec writer who has read quarantine may never build or implement that feature, including in the same session. Clean implementers and builders may use only the approved behavior spec (with a passing leakage verdict) and its listed public references; they must not inspect quarantine. No quarantine material is copied into specs. The quarantine-move PR must update [CLEANROOM-ENFORCEMENT.md](../../agent/CLEANROOM-ENFORCEMENT.md) for the spec pass before phase S starts. Quarantine must leave the public repository before the Apache-only license phase.

## Cleanroom spec-pass process

A maintainer assigns a named feature group to a spec writer. A spec writer may consult public documentation and public behavior, and may read the quarantined reference only during the spec pass. The writer records observable behavior, not implementation: no code, pseudocode, control flow, private identifiers, or copied wording. Use [the feature template](ccl-features/TEMPLATE.md). A different reviewer checks each spec for leakage and records reviewer, date and verdict. A spec writer who read quarantine may never build or implement that feature, including in the same session. Builders receive only the approved spec with a passing leakage verdict and its public references; they never receive or open quarantine. A failed leakage review returns the document for rewriting before handoff. The quarantine-move PR must update [CLEANROOM-ENFORCEMENT.md](../../agent/CLEANROOM-ENFORCEMENT.md) before phase S starts; its current rules prohibit spec writers from having CCL source in context.

## Error contract for unimplemented features

When a requested feature is not implemented, return SQLSTATE `0A000` (`feature_not_supported`) with a concise message that names the unsupported user-visible feature and points to the [FGDb parity index](../parity/README.md). Replace the legacy `XXC01` “requires a CCL binary” contract as feature-specific FGDb behavior is introduced. Do not imply that another binary or license is required.

## Phone-home policy

**Target behavior (delivered in P3):** Update checks will query Future Gadget Laboratories GitHub Releases. Diagnostics reporting and crash reports will be off by default, and no endpoint will be configured by default until FGL operates one. Enabling either requires an explicit operator choice and a documented FGL endpoint. No reporting or crash data will be sent in the default configuration. Until P3, current defaults remain as documented in [operations.md](../operations.md).

## Role audit levels

**Target behavior (delivered in P3):** The setting will be `fgdb.role_audit_log.level`, with `off`, `light` and `full` values and a default of `light`. `off` disables role audit events; `full` enables the complete configured event scope. The exact event set included by `light` is intentionally deferred to the [PAR-210 follow-up](PAR-210-role-audit-log.md). This specification does not define event payloads or implementation. Until P3, the current setting and defaults remain as documented in [PAR-210](PAR-210-role-audit-log.md).

## Out of scope

This P0 does not move or delete CCL material, change a binary, implement replacement features, decide the pgcrypto cipher default, or define the detailed `light` audit event set. Those actions belong to their listed later phases and approvals.

## External links

- [CockroachDB v23.2 licensing FAQs](https://www.cockroachlabs.com/docs/v23.2/licensing-faqs)
- [CockroachDB v23.2 enterprise licensing](https://www.cockroachlabs.com/docs/v23.2/enterprise-licensing)
- [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0)
- [PostgreSQL error codes appendix (`0A000`)](https://www.postgresql.org/docs/current/errcodes-appendix.html)
- [Clean-room design](https://en.wikipedia.org/wiki/Clean-room_design)
- [GitHub REST API: Releases](https://docs.github.com/en/rest/releases/releases)

## How the tests prove it

These are planned checks; this docs phase does not claim they have run.

| Phase / acceptance claim | Planned test or check | Evidence it provides |
| --- | --- | --- |
| P0 docs resolve to maintained pages | Markdown relative-link check | Every relative link added or changed resolves in the repository. |
| P1 FGDb identity and alias behavior | Version output test; build alias checks | The default artifact reports FGDb identity and legacy aliases invoke the intended artifact. |
| P1 no linked CCL code | No-CCL CI guard | The default artifact's dependency/link boundary excludes CCL. |
| P2 no Apache imports of CCL | `disallowed_imports` tests | Guarded Apache packages do not import CCL packages. |
| PQ quarantine excluded | Build, generator, lint, Sonar and coverage exclusion checks | Quarantine does not enter product binaries or developer analysis. |
| P3 safe defaults | Settings tests, diagnostics/crash-report default tests, source review, and cluster tests without a license key | The audit level defaults to `light`; reporting remains off with no endpoint by default. No license-key check or license throttle path remains. A cluster without a license key runs supported features without license-based throttling. |
| S behavior specs accepted | Per-spec acceptance cases plus independent leakage review | Observable requirements are reviewable and contain no implementation expression. |
| P4 replacement behavior | Feature acceptance/conformance tests | Each approved acceptance case passes against an independent FGDb implementation. |
| P7 docs follow settings | Settings docs regeneration and docs link check | Published names and descriptions match setting metadata and link targets. |
| PX quarantine removed | Repository tree and quarantine path check | No quarantine directory remains in the public tree. |
| P8 Apache-only notices | License audit | License files match the post-quarantine Apache-only distribution. |
