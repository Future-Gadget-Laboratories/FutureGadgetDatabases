> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# FGDb parity index

This index points to maintained records of FGDb feature status, known gaps, and planned work.

| Record | Scope |
| --- | --- |
| [Enterprise parity register](../delivery/enterprise-parity.md) | Comparison log and scoped enterprise parity work |
| [PAR-300 cleanroom rebuild plan](PAR-300-ccl-rebuilds.md) | Seven feature groups planned for independent FGDb rebuilds |
| [CCL retirement inventory](../ccl-retirement.md) | Package groups, user-facing features, status, parity references, and disposition |
| [PAR-300 program specification](../spec/PAR-300-enterprise-default.md) | Decisions, phase gates, quarantine and cleanroom process, and error contract |

Unimplemented features return SQLSTATE `0A000` (`feature_not_supported`) and should direct users to the relevant record above.
