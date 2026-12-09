> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# CCL feature spec index

CCL means the CockroachDB Community License. This directory holds behavior-only specifications created in the separately assigned spec pass. It does not contain implementation instructions.

## Rules

- Only assigned spec writers may read quarantine, and only while writing a named feature spec.
- Builders never read quarantine. They receive only an approved behavior spec with a passing leakage verdict and public references.
- A spec writer who read quarantine may never build or implement that feature, including in the same session.
- Record observable inputs, outputs, errors, privileges, metrics and interactions. Do not include code, pseudocode, control flow, private implementation identifiers or copied wording.
- A different reviewer checks every spec for leakage and records the reviewer, date and verdict before handoff.
- The quarantine-move PR must update [CLEANROOM-ENFORCEMENT.md](../../../agent/CLEANROOM-ENFORCEMENT.md) for the spec pass before phase S starts; its current rules prohibit spec writers from having CCL source in context.
- Use [TEMPLATE.md](TEMPLATE.md). Keep acceptance cases stable and traceable to tests.

## Feature groups

“Not started” below applies specifically to PAR-300 phase S-pass specs in this directory. Existing specs are cross-referenced; they do not imply that a new phase S-pass spec or implementation is complete.

| Feature group | Status |
| --- | --- |
| Enterprise license checks (`utilccl`) | out of scope (not planned) |
| Role-based SQL audit | PAR-300 S-pass spec not started; see [PAR-210](../PAR-210-role-audit-log.md) |
| pgcrypto cipher builtins | PAR-300 S-pass spec not started; see [PAR-005](../PAR-005-pgcrypto.md) |
| PL/pgSQL | not started |
| Generic query plans | not started |
| PARTITION BY and subzones | not started |
| Multi-region database | not started |
| Follower reads and tenant KV connector | not started |
| BACKUP/RESTORE and schedules | not started |
| SQL changefeeds / CDC | not started |
| Physical and logical cluster replication | not started |
| Encryption at rest and export storage | not started |
| Encryption options (`baseccl`) | not started |
| Encryption CLI tools | not started |
| IMPORT extensions | not started |
| Workload IMPORT loader | PAR-300 S-pass spec not started; see [PAR-005 workload IMPORT spec](../PAR-005-workload-import-loader.md) |
| JWT SQL login | not started |
| OIDC console sign-on | not started |
| GSSAPI/Kerberos login | not started |
| Security feature group | not started |
| SQL proxy | not started |
| Tenant cost control and usage | not started |
| Tenant span configuration limits | not started |
| Telemetry logging | not started |
| CCL development tools | support group; no feature spec planned |
| Cloud and key-management tests | support group; no feature spec planned |
| Job tests | support group; no feature spec planned |
| Schema changer tests | support group; no feature spec planned |
| Server tests | support group; no feature spec planned |
| `testccl` tests | support group; no feature spec planned |
| Test utilities | support group; no feature spec planned |
| Benchmarks | support group; no feature spec planned |
| Build checks | support group; no feature spec planned |
| Logic-test runners and data | support group; no feature spec planned |
| CCL initialization entry point | support group; no feature spec planned |
| CCL console bundle | support group; no feature spec planned |
| Console node map | not started |
