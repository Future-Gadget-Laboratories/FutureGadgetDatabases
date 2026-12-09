> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# CCL feature spec index

CCL means the CockroachDB Community License. This directory holds behavior-only specifications created in the separately assigned spec pass. It does not contain implementation instructions.

## Rules

- Only assigned spec writers may read quarantine, and only while writing a named feature spec.
- Builders never read quarantine. They receive an approved behavior spec and public references.
- Record observable inputs, outputs, errors, privileges, metrics and interactions. Do not include code, pseudocode, control flow, private implementation identifiers or copied wording.
- A different reviewer checks every spec for leakage and records the reviewer, date and verdict before handoff.
- Use [TEMPLATE.md](TEMPLATE.md). Keep acceptance cases stable and traceable to tests.

## Feature groups

All entries are **not started**.

| Feature group | Status |
| --- | --- |
| Enterprise license checks | not started |
| Role-based SQL audit | not started |
| pgcrypto cipher builtins | not started |
| PL/pgSQL | not started |
| Generic query plans | not started |
| PARTITION BY and subzones | not started |
| Multi-region database | not started |
| Follower reads and tenant KV connector | not started |
| BACKUP/RESTORE and schedules | not started |
| SQL changefeeds / CDC | not started |
| Physical and logical cluster replication | not started |
| Encryption at rest and export storage | not started |
| Encryption CLI tools | not started |
| IMPORT extensions | not started |
| Workload IMPORT loader | not started |
| JWT SQL login | not started |
| OIDC console sign-on | not started |
| GSSAPI/Kerberos login | not started |
| Security feature group | not started |
| SQL proxy | not started |
| Tenant cost control and usage | not started |
| Tenant span configuration limits | not started |
| Telemetry logging | not started |
| CCL development tools | not started |
| Cloud and key-management tests | not started |
| Job tests | not started |
| Schema changer tests | not started |
| Server tests | not started |
| Test utilities, benchmarks and build checks | not started |
| Logic-test runners and data | not started |
| Console node map | not started |
