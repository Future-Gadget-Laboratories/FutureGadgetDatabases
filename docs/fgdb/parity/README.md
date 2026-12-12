> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# FGDb parity index

This index points to maintained records of FGDb feature status, known gaps, and planned work.

| Record | Scope |
| --- | --- |
| [Enterprise parity register](../delivery/enterprise-parity.md) | Comparison log and scoped enterprise parity work |
| [PAR-207 v23.2.16–v23.2.29 public fix-note triage](PAR-207-v23.2.16-29-triage.md) | Public patch release-note triage against the v23.2.15 OSS tree |
| [PAR-300 cleanroom rebuild plan](PAR-300-ccl-rebuilds.md) | Seven feature groups planned for independent FGDb rebuilds |
| [CCL retirement inventory](../ccl-retirement.md) | Package groups, user-facing features, status, parity references, and disposition |
| [PAR-300 program specification](../spec/PAR-300-enterprise-default.md) | Decisions, phase gates, quarantine and cleanroom process, and error contract |

Under the PAR-300 target error contract, unimplemented features will return SQLSTATE `0A000` (`feature_not_supported`) and direct users to the relevant record above; until feature-specific FGDb behavior lands, existing CCL-gated paths continue returning legacy `XXC01` (see [OSS capabilities](../oss-capabilities.md)).
