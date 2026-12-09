> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# CCL retirement inventory

CCL means the CockroachDB Community License. This inventory tracks user-visible feature groups and test/build groups for the phased retirement program. Counts are the inventory snapshot used for P0; package names and counts do not describe package internals. Every listed group moves to quarantine in PQ. The quarantine is temporary and must leave the public repository before the Apache-only license phase.

Status terms describe the current FGDb plan: `exists`, `partial`, `planned`, `missing` or `rebuild`. Parity rows are identifiers from the existing feature matrix where one is assigned; `n/a` means no row is assigned in the source inventory.

| Package group | Files / Go / tests | User-facing feature or group | FGDb status | Parity row | Disposition |
| --- | ---: | --- | --- | --- | --- |
| `utilccl` | 12 / 8 / 4 | Enterprise license checks (not planned) | missing | n/a | moves to quarantine in PQ; FGDb replacement (license keys and enforcer not planned) |
| `auditloggingccl` | 4 / 3 / 2 | Role-based SQL audit | exists | 9 | moves to quarantine in PQ; FGDb replacement |
| `pgcryptoccl` | 12 / 10 / 5 | pgcrypto cipher builtins | partial | 14 | moves to quarantine in PQ; FGDb replacement |
| `plpgsqlccl` | 2 / 1 / 0 | PL/pgSQL | planned | 14 | moves to quarantine in PQ; FGDb replacement |
| `gqpccl` | 2 / 1 / 0 | Generic query plans | planned | 15 | moves to quarantine in PQ; FGDb replacement |
| `partitionccl` | 8 / 7 / 6 | PARTITION BY and subzones | partial | 12, 16 | moves to quarantine in PQ; FGDb replacement |
| `multiregionccl` | 21 / 15 / 13 | Multi-region database | missing | 10 | moves to quarantine in PQ; FGDb replacement |
| `kvccl` | 23 / 15 / 7 | Follower reads; tenant KV connector | partial | 10 | moves to quarantine in PQ; FGDb replacement |
| `backupccl` | 523 / 84 / 42 | BACKUP/RESTORE and schedules | partial | 4, 5, 6, 7, 19 | moves to quarantine in PQ; FGDb replacement |
| `changefeedccl` | 162 / 144 / 54 | SQL changefeeds / CDC | missing | 8 | moves to quarantine in PQ; FGDb replacement |
| `streamingccl` | 75 / 59 / 25 | Physical and logical cluster replication | missing | 20, 21 | moves to quarantine in PQ; FGDb rebuild (more robust and secure) |
| `storageccl` | 22 / 14 / 8 | Encryption at rest and export storage | missing | 7, 13 (tentative) | moves to quarantine in PQ; FGDb replacement |
| `baseccl` | 4 / 2 / 1 | Encryption options | missing | 7 | moves to quarantine in PQ; FGDb replacement |
| `cliccl` | 15 / 13 / 2 | Encryption CLI tools | missing | 7 | moves to quarantine in PQ; FGDb replacement |
| `importerccl` | 3 / 2 / 2 | IMPORT extensions and tests | partial | 2 | moves to quarantine in PQ; FGDb replacement |
| `workloadccl` | 14 / 10 / 5 | Workload IMPORT data loader | planned | 13 | moves to quarantine in PQ; FGDb replacement |
| `jwtauthccl` | 9 / 5 / 3 | JWT SQL login | missing | 9 | moves to quarantine in PQ; FGDb replacement |
| `oidcccl` | 8 / 7 / 3 | OIDC console sign-on | missing | 9 | moves to quarantine in PQ; FGDb replacement |
| `gssapiccl` | 4 / 3 / 0 | GSSAPI/Kerberos login | missing | 23 | moves to quarantine in PQ; FGDb rebuild (more robust and secure) |
| `securityccl` | 6 / 5 / 0 | Security feature group, classification pending | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `sqlproxyccl` | 87 / 73 / 31 | SQL proxy for multi-tenant use | missing | n/a | moves to quarantine in PQ; FGDb rebuild (more robust and secure) |
| `multitenantccl` | 51 / 22 / 10 | Tenant cost control and usage | missing | n/a | moves to quarantine in PQ; FGDb rebuild (more robust and secure) |
| `spanconfigccl` | 114 / 15 / 15 | Tenant span configuration limits | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `telemetryccl` | 10 / 3 / 3 | Telemetry logging | missing | n/a | moves to quarantine in PQ; FGDb rebuild (more robust and secure) |
| `cmdccl` | 4 / 2 / 0 | CCL development tools | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `cloudccl` | 21 / 10 / 10 | Cloud and key-management tests | missing | 7 | moves to quarantine in PQ; FGDb replacement |
| `jobsccl` | 3 / 2 / 2 | Tests | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `schemachangerccl` | 31 / 5 / 4 | Schema changer tests | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `serverccl` | 26 / 21 / 19 | Server tests | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `testccl` | 20 / 15 / 15 | Tests | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `testutilsccl` | 3 / 2 / 0 | Test utilities | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `benchccl` | 4 / 2 / 2 | Benchmarks | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `buildccl` | 2 / 1 / 0 | Build checks | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `logictestccl` | 121 / 18 / 17 | Logic-test runners and data | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `sqlitelogictestccl` | 5 / 3 / 2 | Logic-test data | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `ccl_init.go` | 1 / — / — | CCL initialization entry point | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `pkg/ui/distccl` | 4 / — / — | CCL console bundle | missing | n/a | moves to quarantine in PQ; FGDb replacement |
| `pkg/ui/workspaces/db-console/ccl` | 41 / — / — | Console node map | missing | supported console row | moves to quarantine in PQ; FGDb rebuild (more robust and secure) |

“FGDb replacement” means the user-facing capability or supporting project coverage is to be supplied in FGDb according to a later approved spec. It does not claim that a replacement is already implemented. The seven rebuild priorities are also indexed in [the PAR-300 parity plan](parity/PAR-300-ccl-rebuilds.md).
