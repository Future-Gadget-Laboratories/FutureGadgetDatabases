> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# PAR-210 — gated role-based SQL audit logging

Version: v2, 2026-11-18, with the upstream-name alias decision recorded on
2026-12-09. Behavior authority: the maintainer-provided PAR-210 packet task.
The maintainer approved on 2026-12-02 that FGDb accepts the upstream setting names as
aliases of the `fgdb.` settings. Implementation and this behavior record use
that handoff and the allowed OSS tree. Maintainer review remains pending;
build-host conformance for the original feature passed at `8792062a` (Nov 22
2026). This document records the supplied requirements and that approved alias
decision. See [CLEANROOM.md](../CLEANROOM.md).

See the [role-based SQL audit logging feature guide](../features/role-audit-log.md) for implementation details and test evidence.

## Settings and gate

All three settings are public application-level settings, listed by
`SHOW CLUSTER SETTINGS` and configurable independently inside a virtual cluster
through the normal cluster-setting privileges.

| Preferred setting | Alias | Type | Default | Behavior |
| --- | --- | --- | --- | --- |
| `fgdb.role_audit_log.enabled` | none | boolean | `false` | Enables this FGDb feature when the configuration string is also nonempty. |
| `fgdb.sql.log.user_audit` | `sql.log.user_audit` | string | empty | Ordered, newline-separated `USER/ROLE STATEMENT_FILTER` rows. Setting validation and runtime loading reject values over 64 KiB or 1,000 non-empty rows with SQLSTATE `53400`. The existing OSS parser validates values within both limits. |
| `fgdb.sql.log.user_audit.reduced_config.enabled` | `sql.log.user_audit.reduced_config.enabled` | boolean | `false` | Caches the matching rule once per session, at its first eligible SQL audit event. |

The preferred name is also the persisted key. Each alias is registered with
`settings.WithRetiredName`, so `SET CLUSTER SETTING` and `SHOW CLUSTER SETTING`
resolve either name through `settings.NameToKey` to that one key. There is one
stored value and no precedence between two settings. `SHOW CLUSTER SETTINGS`
lists the preferred `fgdb.` name only. Using an alias emits the existing OSS
notice that the name is an alias for the preferred setting. Validation, the
64 KiB and 1,000-row limits, SQLSTATE `53400`, `ApplicationLevel`, and the gate
apply to both names because they are the same setting.

`settings.WithName` was not used. That option would make the upstream name
preferred and would mark the `fgdb.` key as retired. The approval is to accept
the upstream names as aliases of the existing `fgdb.` settings, so the `fgdb.`
name stays preferred.

A second setting under the upstream name, with the `fgdb.` value winning when
non-empty, was rejected. It would store two values.

With the gate off, SQL execution retains its OSS behavior and emits no
role-based audit events, even with a nonempty configuration or a cached match,
including when the rules were written under `sql.log.user_audit`. An empty
configuration also disables this audit path while the gate is on.

Example configuration (requires the appropriate cluster-setting privilege):

```sql
SET CLUSTER SETTING fgdb.sql.log.user_audit = e'test_role ALL\nALL NONE';
SET CLUSTER SETTING sql.log.user_audit = e'test_role ALL\nALL NONE';
SET CLUSTER SETTING fgdb.role_audit_log.enabled = true;
```

`sql.log.user_audit` writes the same value as `fgdb.sql.log.user_audit` and
notices that `fgdb.sql.log.user_audit` is the preferred name. The same pairing
applies to `sql.log.user_audit.reduced_config.enabled` and
`fgdb.sql.log.user_audit.reduced_config.enabled`.

## Matching and updates

Rows are considered in their written order. A row matches the executing username,
any role membership recognized by the OSS membership resolver, or the special
role `ALL`, which matches everyone. The first matching row wins. Its filter is
`ALL` to log statements or `NONE` to suppress them. No match produces no event.
Names and filters follow the OSS parser's normalization and validation rules;
duplicate roles, reserved names, missing filters, and unknown filters are rejected.

Without reduced configuration, existing sessions use the updated configuration
as soon as the setting is applied on their SQL server. Configuration is also
loaded when the server starts. A runtime parse failure preserves the last
successfully parsed configuration and produces a warning without the raw input
or role names.

With reduced configuration, a session retains its first matching rule, including
a `NONE` rule or no match. Later configuration and membership changes do not
recompute that cached decision. New sessions use the current configuration.
The gate and the nonempty-string check still apply to every statement, including
sessions with a cached rule. Disabling the gate stops their audit events.

The existing matching engine scans ordered rows, O(rows) per match. This feature
adds no alternative data structure or matching algorithm. Reduced configuration
reuses the OSS session cache; no performance improvement is claimed without
measurement.

## Events and scope

Eligible statements emit the existing `role_based_audit_event` structured event
on `SENSITIVE_ACCESS`, including the matched role and existing SQL event details.
The OSS event builder and redaction behavior are unchanged. These are external
log events, not rows in `system.eventlog`. Configure log sinks and protect access
to sensitive SQL logs using the existing logging facilities.

The existing OSS exclusions for internal executors and reserved users remain.
Table-access and admin audit logging are independent and unchanged. This slice
adds no license check, CCL interoperability guarantee, new event format,
persistent audit store, or additional statement filters. It does accept
`sql.log.user_audit` and `sql.log.user_audit.reduced_config.enabled` as
aliases, as approved on 2026-12-02.

## Tests

- `TestSettingNamesAndDefaults`: names, empty/off defaults, application-level class,
  and public visibility.
- `TestUpstreamNamesShareOneValue`: each upstream name resolves to the same key
  as its `fgdb.` setting, the `fgdb.` name stays active, the upstream name is
  non-preferred, both names show one value, and the gate default remains `false`.
- `TestUpstreamNameValidationParity`: parse errors and both size limits return
  the same error text and SQLSTATE through `sql.log.user_audit` as through the
  `fgdb.` setting.
- `TestUpstreamAuditAlias`: with the gate off, rules set through
  `sql.log.user_audit` emit no `role_based_audit_event` and `SELECT` still
  returns its row; with the gate on, the same rules emit the event; `SHOW` of
  both names returns one value; reduced-configuration caching follows
  `sql.log.user_audit.reduced_config.enabled`; turning the gate off stops events
  from a session that cached an inclusive rule.
- `TestValidation`: valid inputs and rejection of malformed or reserved inputs.
- `TestHookSemantics`: disabled/configured combinations, enabled-but-empty, and
  the reduced-configuration boolean.
- `TestConfigureAndOnChange`: initial configuration, live replacement, and clearing.
- `TestUserAuditConfigLimits`: setting validation rejects configurations over
  64 KiB or 1,000 non-empty rows.
- `TestBadRuntimeConfigKeepsPrevious`: invalid runtime input retains the previous rule.
- `TestOversizedRuntimeConfigKeepsPrevious`: oversized runtime input retains
  the previous configuration.
- `TestMatchingRules`: first matching role, username precedence, `ALL`, and `NONE`.
- `TestRoleAuditEvents`: a real user with role membership; sensitive-access event
  contents; gate off; immediate config updates on an existing session; empty
  config; reduced caching for both included and excluded sessions; new-session
  matching; gate off after a session has cached an included rule. Runs inside a
  shared-process secondary tenant to cover application-level settings, using
  the embedded client certificate for `testuser`. After setting changes, waits
  for parsed configuration publication or the corresponding boolean hook before
  running statements that assert audit behavior.
- Logic file `fgdb_audit` (local): public listing, defaults, invalid `SET`, SQL
  success with the gate off and a nonempty config, and ordinary cluster-setting
  authorization. The same file shows the upstream names' defaults, rejects
  oversize and parse errors on `sql.log.user_audit` with SQLSTATE `53400` for
  the size limits, checks that `SET` and `SHOW` of each alias see the `fgdb.`
  value, checks the alias notice, checks that `SHOW CLUSTER SETTINGS` does not
  list the alias names as separate settings, and checks that `SELECT` still
  succeeds for an ordinary user while the gate is off.

Build-host commands (not executed by the restricted builder):

```sh
bazel test //pkg/fgdb/auditlog:auditlog_test
bazel test //pkg/sql/logictest/tests/local:local_test --test_filter=TestLogic_fgdb_audit
./dev testlogic --files=fgdb_audit
```

The local logic-test registration already lists `fgdb_audit`. Editing that
file does not require regenerating wrappers. On the build host at head
`8792062a` (Nov 22 2026), before these aliases, `bazel test
//pkg/fgdb/auditlog:auditlog_test` and logictest `fgdb_audit` (config `local`)
passed. The alias cases were not executed in the 2026-12-09 worktree: `go test`
and `go vet` stopped on missing generated sources (`pkg/blobs/blobspb`). `gofmt
-l pkg/fgdb/auditlog` printed nothing.

## Cleanroom sources

- Maintainer handoff: PAR-210 task packet, public behavior and FGDb settings design.
- Public behavioral reference supplied in that handoff:
  <https://www.cockroachlabs.com/docs/v23.2/role-based-audit-logging>.
  No network retrieval was performed in this task.
- Allowed OSS v23.2.15 lineage in this worktree: `pkg/sql/auditlogging`,
  `pkg/sql/audit_logging.go`, `pkg/sql/exec_log.go`, OSS SQL audit tests,
  `pkg/settings` (`WithRetiredName`, `NameToKey`), `pkg/sql/set_cluster_setting.go`,
  `pkg/sql/show_cluster_setting.go`, `pkg/server/server_sql.go`, and `pkg/fgdb/gate`.
- FGDb gate context: [PAR-001](PAR-001-gate-contract.md) and
  [PAR-005](PAR-005-pgcrypto.md). Default-off preserves the existing SQL audit path.
- Shipped binary and targeted tests are unaffected. `pkg/cmd/cockroach-oss/BUILD.bazel`
  disallows imports under `pkg/ccl`. `pkg/cmd/cockroach-oss/main.go` imports
  `pkg/cli`, and `pkg/cli` imports `pkg/server`, which blank-imports
  `pkg/fgdb/auditlog`. The alias registration therefore runs in
  `//pkg/cmd/cockroach-oss` without linking `pkg/ccl`.
  `//pkg/fgdb/auditlog:auditlog_test` and
  `//pkg/sql/logictest/tests/local:local_test` (the `fgdb_audit` logic test)
  depend on `//pkg/server` and do not depend on `//pkg/ccl`. Those three
  register each name once. This was checked from those BUILD and Go files. A
  text scan of the BUILD files outside `pkg/ccl` found no `//pkg/ccl`
  dependency in the transitive dependency closure of those three targets
  (`//pkg/cmd/cockroach-oss:cockroach-oss_lib` for the binary). The only
  `//pkg/ccl` mention reached was a `__subpackages__` visibility entry on a
  test-data filegroup.
- Known limitation: init panic in targets that link both registrations. The
  upstream-name aliases were approved by the maintainer on 2026-12-02. Any other
  process that also links the upstream-name registration panics at init.
  Path search, without reading `pkg/ccl` implementation, found
  `sql.log.user_audit` and `settings.RegisterStringSetting` in
  `pkg/ccl/auditloggingccl/audit_log_config.go`. `//pkg/ccl` lists
  `//pkg/ccl/auditloggingccl`, and `pkg/ccl/ccl_init.go` blank-imports it.
  The reviewer did not check these `pkg/ccl` statements, because `pkg/ccl`
  is outside the cleanroom boundary. Outside `pkg/ccl`,
  `docs/generated/settings/settings.html` lists `sql.log.user_audit` and
  `sql.log.user_audit.reduced_config.enabled`, generated by
  `//pkg/cmd/cockroach-short`, which links `//pkg/ccl`.
  The FGDb side registers the same `sql.log.user_audit` and
  `sql.log.user_audit.reduced_config.enabled` names as aliases. The second
  registration panics in `checkNameFound` (`pkg/settings/registry.go`). The
  targets below fail at init. Options for removing the panic: (a) FGDb stops
  building those targets, (b) the alias is registered conditionally, or the
  `pkg/ccl`-side registration is removed by a separate Enterprise-free
  change, or (c) drop the aliases and keep the `fgdb.` names only, which
  would reverse the approved alias.
  Verified affected targets (BUILD files outside `pkg/ccl`):
  - `//pkg/cmd/cockroach` (imports `//pkg/ccl` and `//pkg/cli`; `//pkg/cli`
    depends on `//pkg/server`)
  - `//pkg/cmd/cockroach-short` (same `//pkg/ccl` and `//pkg/cli` imports)
  - `//pkg/settings/lint:lint_test` (deps include `//pkg/ccl` and `//pkg/server`)
  - `//docs/generated/settings:settings`
  - `//docs/generated/settings:settings_for_tenants` (both settings genrules
    execute `//pkg/cmd/cockroach-short` `gen settings-list`;
    `pkg/gen/BUILD.bazel` and `pkg/cmd/gen*` define no settings-list genrule,
    and `pkg/gen/docs.bzl` only names these generated files)
  - `//docs/generated/metrics:metrics` (executes `//pkg/cmd/cockroach-short`
    `gen metric-list`; verified, and it is not a settings-list genrule)
  - `//pkg/sql/logictest/tests/cockroach-go-testserver-upgrade-to-master:cockroach-go-testserver-upgrade-to-master_test`
    (data dependency on `//pkg/cmd/cockroach-short`, which
    `pkg/sql/logictest/logic.go` starts)
  These test binaries depend on both `//pkg/ccl` and `//pkg/server`:
  - `//pkg/bench:bench_test` (`//pkg/bench` imports `pkg/ccl` in
    `foreachdb.go`; `main_test.go` imports `pkg/server`)
  - `//pkg/configprofiles:configprofiles_test`
  - `//pkg/internal/sqlsmith:sqlsmith_test`
  - `//pkg/jobs/jobsprofiler:jobsprofiler_test`
  - `//pkg/kv/kvserver:kvserver_test`
  - `//pkg/sql:sql_test`
  - `//pkg/sql/catalog/redact:redact_test`
  - `//pkg/sql/colenc:colenc_test`
  - `//pkg/sql/importer:importer_test`
  - `//pkg/sql/randgen:randgen_test`
  - `//pkg/sql/schemachanger/scbuild:scbuild_test`
  - `//pkg/sql/schemachanger/scplan:scplan_test`
  - `//pkg/sql/tests:tests_test`
  - `//pkg/util/tracing:tracing_test`
  Not verified by the reviewer: `//pkg/ccl/auditloggingccl:auditloggingccl_test`
  (builder reports that it embeds the registering library and that its BUILD
  deps include `//pkg/server`; this needs reading `pkg/ccl`). Not verified:
  targets that depend on a `//pkg/ccl/...` subpackage other than the
  `//pkg/ccl` aggregator, and other consumers of `//pkg/bench` such as
  `//pkg/bench/cmd/pgbenchsetup` (its `//pkg/server` dependency was not
  checked). No Bazel query was run. The BUILD-file scan for direct
  `//pkg/ccl` dependencies was a text scan outside `pkg/ccl`.

No proprietary source or newer upstream source was consulted for the
implementation. The `pkg/ccl` statements above come from the builder's path
search and are not independently verified. The maintainer
must review this local change and run conformance before landing it.
