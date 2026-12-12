> **FGL page.** Future Gadget Laboratories wrote this for FutureGadgetDatabases.
> It is not a Cockroach Labs document.

# Role-based SQL audit logging

## Overview

Database administrators can audit SQL statements executed by selected users or
members of selected roles. FGDb emits a structured `role_based_audit_event` on
the `SENSITIVE_ACCESS` logging channel when an eligible statement matches an
inclusive rule. The feature defaults to off.

## Spec

[PAR-210](../spec/PAR-210-role-audit-log.md) defines the FGDb settings and gate,
ordered rule matching, live configuration updates, optional session caching, and
event scope. The [cross-reference](#spec--code--test-cross-reference) maps those
requirements to the implementation and targeted tests.

## How it works

1. `pkg/server/server_sql.go` imports `pkg/fgdb/auditlog` for its `init` hooks.
   Each SQL server calls `ConfigureRoleBasedAuditClusterSettings` during setup.
   `configure` subscribes to setting changes before loading the initial value.
   `applyConfig` publishes a successfully parsed configuration under the write
   lock. A runtime parse failure retains the last good configuration and logs a
   warning that omits the raw value and parser error.
   `fgdb.sql.log.user_audit` and
   `fgdb.sql.log.user_audit.reduced_config.enabled` are the preferred names and
   the persisted keys. `sql.log.user_audit` and
   `sql.log.user_audit.reduced_config.enabled` are non-preferred aliases of
   those keys (`settings.WithRetiredName`). `SET` and `SHOW` of either name in
   a pair use one value. `SHOW CLUSTER SETTINGS` lists the `fgdb.` name.
2. `planner.maybeLogStatement` calls `planner.maybeAuditRoleBasedAuditEvent`.
   `planner.shouldNotRoleBasedAudit` checks the boolean gate and the raw string
   before role membership lookup, then excludes reserved users and internal
   executors. The OSS membership resolver supplies the user's role memberships.
   `AuditConfigLock.GetMatchingAuditSetting` uses the first row that matches a
   membership, the username, or `ALL` (everyone). The filter `ALL` includes the
   statement and `NONE` suppresses it. No matching row produces no event. The
   ordered scan takes O(number of rows) per match.
3. With reduced configuration off, an existing session uses the current parsed
   configuration for each eligible statement. With it on, the first eligible
   SQL event initializes `planner.reducedAuditConfig` with an `ALL` rule, a
   `NONE` rule, or no match. Configuration and membership changes leave that
   decision in place. New sessions initialize from the current configuration.
4. `auditevents.RoleBasedAuditEvent.BuildAuditEvent` supplies the matched role
   and common SQL event details via the existing event and redaction machinery.
   `planner.logEventsOnlyExternally` routes the event through configured log
   sinks and bypasses `system.eventlog`.
   Cluster settings store the configuration. The parsed rules and the session
   decision live in memory, and events are written only to log sinks.

## External references

- CockroachDB v23.2 documents `sql.log.user_audit`, the ordered rule syntax, and
  the optional reduced configuration. [Role-based SQL Audit Logging](https://docs.cockroachlabs.com/docs/v23.2/role-based-audit-logging)
- CockroachDB v23.2 describes role-based audit events and the other events that share
  `SENSITIVE_ACCESS`. [Logging Levels and Channels](https://docs.cockroachlabs.com/docs/v23.2/logging)
- CockroachDB v23.2 documents cluster setting names and `SET` / `SHOW CLUSTER SETTING`.
  [Cluster Settings](https://docs.cockroachlabs.com/docs/v23.2/cluster-settings)
- CockroachDB documents the separate per-table audit control,
  `ALTER TABLE ... EXPERIMENTAL_AUDIT`. [ALTER TABLE](https://docs.cockroachlabs.com/docs/stable/alter-table)
- PostgreSQL's pgAudit extension offers session and object audit logging and
  provides a separate model for comparison. [pgAudit](https://github.com/pgaudit/pgaudit)
- PostgreSQL's built-in statement logging selects by statement class through
  `log_statement`. [PostgreSQL Error Reporting and Logging](https://www.postgresql.org/docs/18/runtime-config-logging.html#GUC-LOG-STATEMENT)

## Configuration and gating

| Preferred setting | Alias | Default | Effect |
| --- | --- | --- | --- |
| `fgdb.role_audit_log.enabled` | none | `false` | Allows role auditing when the configuration string is nonempty. |
| `fgdb.sql.log.user_audit` | `sql.log.user_audit` | empty string | Ordered, newline-separated `USER/ROLE STATEMENT_FILTER` rows. The limit is 64 KiB (65,536 bytes) and 1,000 non-empty rows. |
| `fgdb.sql.log.user_audit.reduced_config.enabled` | `sql.log.user_audit.reduced_config.enabled` | `false` | Caches the first eligible audit decision in the session. |

Setting validation and runtime loading enforce both limits before parsing.
Whitespace-only lines count toward the byte limit. Each line with non-whitespace
content counts toward the row limit. A limit violation returns SQLSTATE `53400`
and names the exceeded limit without including the setting value. A rejected
runtime load retains the last successfully parsed configuration.

All three settings are public `ApplicationLevel` settings and can be configured
per virtual cluster with ordinary cluster-setting privileges. For example, to
audit a role named `test_role`, set the configuration before enabling the gate.

```sql
SET CLUSTER SETTING sql.log.user_audit = e'test_role ALL\nALL NONE';
SET CLUSTER SETTING fgdb.role_audit_log.enabled = true;
```

`SET` or `SHOW` of `sql.log.user_audit` uses the same value as
`fgdb.sql.log.user_audit` and notices that the `fgdb.` name is preferred.
`sql.log.user_audit.reduced_config.enabled` pairs the same way with
`fgdb.sql.log.user_audit.reduced_config.enabled`. Writing the rules under
either name still produces no audit events while `fgdb.role_audit_log.enabled`
is `false`.

Set `fgdb.role_audit_log.enabled` to `false` to turn role auditing off while
keeping the rules. Clearing `fgdb.sql.log.user_audit` or `sql.log.user_audit`
also stops role audit events, including in sessions with cached inclusive
rules. The gate-off query path retains ordinary SQL behavior. The gate
evaluates the flag and string without a license or a mixed-version activation
check.

The maintainer approved these aliases on 2026-12-02. The implementation uses
`settings.WithRetiredName` so both names in a pair are one setting. A second
setting with fallback precedence was not used.

## Spec → code → test cross-reference

| Spec requirement | Code | Test |
| --- | --- | --- |
| [Public settings, defaults, and virtual-cluster scope](../spec/PAR-210-role-audit-log.md#settings-and-gate) | [`enabled`, `userAudit`, `reducedConfig`](../../../pkg/fgdb/auditlog/auditlog.go#L37) | [`auditlog_test.go` `TestSettingNamesAndDefaults`](../../../pkg/fgdb/auditlog/auditlog_test.go#L40); [`fgdb_audit` public listing and three default-value queries](../../../pkg/sql/logictest/testdata/logic_test/fgdb_audit#L4); [`integration_test.go` `TestRoleAuditEvents`](../../../pkg/fgdb/auditlog/integration_test.go#L53) runs in a shared-process secondary tenant. |
| [Ordinary setting authorization](../spec/PAR-210-role-audit-log.md#settings-and-gate) | [`checkPrivilegesForSetting`](../../../pkg/sql/set_cluster_setting.go#L70) | [`fgdb_audit` `testuser` attempts to enable the gate and receives a privilege error](../../../pkg/sql/logictest/testdata/logic_test/fgdb_audit#L47). |
| [Gate off with configured rules preserves query results and suppresses events, even with a cached match](../spec/PAR-210-role-audit-log.md#settings-and-gate) | [`UserAuditEnabled` hook](../../../pkg/fgdb/auditlog/auditlog.go#L75), [`planner.shouldNotRoleBasedAudit`](../../../pkg/sql/audit_logging.go#L151) | [`auditlog_test.go` `TestHookSemantics`](../../../pkg/fgdb/auditlog/auditlog_test.go#L142); [`integration_test.go` `TestRoleAuditEvents`, `gate off`](../../../pkg/fgdb/auditlog/integration_test.go#L63) and [`reduced config caches per session`, gate disabled after caching](../../../pkg/fgdb/auditlog/integration_test.go#L270); [`fgdb_audit` `SELECT 210` as `testuser` after configuring rules](../../../pkg/sql/logictest/testdata/logic_test/fgdb_audit#L37). |
| [Empty configuration suppresses events when enabled, even with a cached match](../spec/PAR-210-role-audit-log.md#settings-and-gate) | [`UserAuditEnabled` hook](../../../pkg/fgdb/auditlog/auditlog.go#L75), [`planner.shouldNotRoleBasedAudit`](../../../pkg/sql/audit_logging.go#L151) | [`auditlog_test.go` `TestHookSemantics`, `enabled empty`](../../../pkg/fgdb/auditlog/auditlog_test.go#L142); [`integration_test.go` `TestRoleAuditEvents`, `enabled empty`](../../../pkg/fgdb/auditlog/integration_test.go#L74) and [`reduced config caches per session`, clearing after caching](../../../pkg/fgdb/auditlog/integration_test.go#L262). |
| [Rule validation and normalization](../spec/PAR-210-role-audit-log.md#matching-and-updates) | [`userAudit` validator](../../../pkg/fgdb/auditlog/auditlog.go#L57), [`auditlogging.Parse`](../../../pkg/sql/auditlogging/parser.go#L24) | [`auditlog_test.go` `TestValidation`](../../../pkg/fgdb/auditlog/auditlog_test.go#L68) covers valid rows and missing, invalid, extra, duplicate, and reserved inputs; [`fgdb_audit` invalid `SET` with filter `SELECT`](../../../pkg/sql/logictest/testdata/logic_test/fgdb_audit#L28). Case normalization is inherited and has no dedicated case in these targets. |
| [Configuration size limits](../spec/PAR-210-role-audit-log.md#settings-and-gate) | [`parseUserAuditConfig`](../../../pkg/fgdb/auditlog/auditlog.go#L115) | [`TestUserAuditConfigLimits`](../../../pkg/fgdb/auditlog/auditlog_test.go#L91) checks both inclusive limits, blank lines, SQLSTATE, and omission of role names from limit errors. [`TestOversizedRuntimeConfigKeepsPrevious`](../../../pkg/fgdb/auditlog/auditlog_test.go#L212) checks that runtime rejection preserves the previous configuration. |
| [First matching username, membership, or `ALL` row wins; `ALL`, `NONE`, or no match determines emission](../spec/PAR-210-role-audit-log.md#matching-and-updates) | [`AuditConfig.getMatchingAuditSetting`](../../../pkg/sql/auditlogging/audit_log.go#L113), [`planner.maybeAuditRoleBasedAuditEvent`](../../../pkg/sql/audit_logging.go#L44) | [`auditlog_test.go` `TestMatchingRules`](../../../pkg/fgdb/auditlog/auditlog_test.go#L230) covers ordering and both filters; [`TestConfigureAndOnChange`](../../../pkg/fgdb/auditlog/auditlog_test.go#L172) checks no match after clearing; [`integration_test.go` `TestRoleAuditEvents`, `enabled role event`, `live config NONE`, and `live config ALL`](../../../pkg/fgdb/auditlog/integration_test.go#L65). No dedicated nonempty unmatched configuration case. |
| [Load at startup and apply live updates to existing sessions in normal mode](../spec/PAR-210-role-audit-log.md#matching-and-updates) | [SQL startup hook](../../../pkg/server/server_sql.go#L1384), [`configure`](../../../pkg/fgdb/auditlog/auditlog.go#L84) | [`auditlog_test.go` `TestConfigureAndOnChange`](../../../pkg/fgdb/auditlog/auditlog_test.go#L172) exercises initial load, replacement, and clearing; [`integration_test.go` `TestRoleAuditEvents`, `live config NONE` and `live config ALL`](../../../pkg/fgdb/auditlog/integration_test.go#L66). |
| [Retain the last good configuration and omit input from runtime warnings](../spec/PAR-210-role-audit-log.md#matching-and-updates) | [`configure`, `applyConfig`](../../../pkg/fgdb/auditlog/auditlog.go#L84) | [`auditlog_test.go` `TestBadRuntimeConfigKeepsPrevious`](../../../pkg/fgdb/auditlog/auditlog_test.go#L190) asserts retention at the application boundary. Warning contents have no dedicated assertion. |
| [Reduced mode caches a session decision and uses current rules for new sessions](../spec/PAR-210-role-audit-log.md#matching-and-updates) | [`UserAuditReducedConfigEnabled` hook](../../../pkg/fgdb/auditlog/auditlog.go#L78), [`planner.logReducedAuditConfig`, `planner.initializeReducedAuditConfig`](../../../pkg/sql/audit_logging.go#L94) | [`auditlog_test.go` `TestHookSemantics`](../../../pkg/fgdb/auditlog/auditlog_test.go#L142) checks the boolean hook; [`integration_test.go` `TestRoleAuditEvents`, `reduced config caches per session`](../../../pkg/fgdb/auditlog/integration_test.go#L78) checks cached `ALL` and `NONE` plus new sessions. Cached no-match decisions and membership changes have no dedicated case. |
| [Structured sensitive-access event with the matched role and existing SQL fields](../spec/PAR-210-role-audit-log.md#events-and-scope) | [`BuildAuditEvent`](../../../pkg/sql/auditlogging/auditevents/role_based_audit_event.go#L28), [`RoleBasedAuditEvent.LoggingChannel`](../../../pkg/util/log/eventpb/eventlog_channels_generated.go#L62), [`planner.logEventsOnlyExternally`](../../../pkg/sql/exec_log.go#L525) | [`integration_test.go` `TestRoleAuditEvents`, `enabled role event`](../../../pkg/fgdb/auditlog/integration_test.go#L65) captures the type, channel, user, role, and statement. Sink redaction and absence from `system.eventlog` have no dedicated assertions. |
| [Internal executor and reserved-user exclusions; table and admin audit remain independent](../spec/PAR-210-role-audit-log.md#events-and-scope) | [`planner.shouldNotRoleBasedAudit`](../../../pkg/sql/audit_logging.go#L151), [`planner.maybeAuditSensitiveTableAccessEvent`](../../../pkg/sql/audit_logging.go#L26), [admin audit path](../../../pkg/sql/exec_log.go#L290) | These are inherited OSS paths. The PAR-210 targets have no dedicated assertions for them. |
| [FGDb names and existing filters, event format, and storage](../spec/PAR-210-role-audit-log.md#events-and-scope) | [Setting registrations](../../../pkg/fgdb/auditlog/auditlog.go#L37), [`parseStatementFilter`](../../../pkg/sql/auditlogging/parser.go#L116), [`planner.logEventsOnlyExternally`](../../../pkg/sql/exec_log.go#L525) | [`auditlog_test.go` `TestSettingNamesAndDefaults`](../../../pkg/fgdb/auditlog/auditlog_test.go#L40) asserts the FGDb names and [`TestValidation`](../../../pkg/fgdb/auditlog/auditlog_test.go#L68) checks accepted and rejected filters. Audit storage has no dedicated test. |
| [Upstream names are aliases of the fgdb settings and share one value](../spec/PAR-210-role-audit-log.md#settings-and-gate) | [`userAudit` and `reducedConfig` `WithRetiredName`](../../../pkg/fgdb/auditlog/auditlog.go#L52), [`settings.WithRetiredName`](../../../pkg/settings/options.go#L49), [`settings.NameToKey`](../../../pkg/settings/registry.go#L378) | [`TestUpstreamNamesShareOneValue`](../../../pkg/fgdb/auditlog/auditlog_test.go#L252); [`fgdb_audit` `SET`/`SHOW` of `sql.log.user_audit` and the reduced-config alias](../../../pkg/sql/logictest/testdata/logic_test/fgdb_audit#L82); [`TestUpstreamAuditAlias`](../../../pkg/fgdb/auditlog/integration_test.go#L83) compares `SHOW` of both names. |
| [Validation parity for the upstream configuration name](../spec/PAR-210-role-audit-log.md#settings-and-gate) | [`parseUserAuditConfig`](../../../pkg/fgdb/auditlog/auditlog.go#L115) | [`TestUpstreamNameValidationParity`](../../../pkg/fgdb/auditlog/auditlog_test.go#L283); [`fgdb_audit` parse error and both limit errors on `sql.log.user_audit`](../../../pkg/sql/logictest/testdata/logic_test/fgdb_audit#L73). |
| [Gate off and gate on when rules are set through the upstream name](../spec/PAR-210-role-audit-log.md#settings-and-gate) | [`UserAuditEnabled` hook](../../../pkg/fgdb/auditlog/auditlog.go#L75) | [`TestUpstreamAuditAlias`, `gate off` and `gate on`](../../../pkg/fgdb/auditlog/integration_test.go#L93); [`fgdb_audit` `SELECT 210` after `sql.log.user_audit`](../../../pkg/sql/logictest/testdata/logic_test/fgdb_audit#L135). |
| [Reduced configuration through the upstream boolean name](../spec/PAR-210-role-audit-log.md#matching-and-updates) | [`reducedConfig` alias](../../../pkg/fgdb/auditlog/auditlog.go#L67), [`UserAuditReducedConfigEnabled` hook](../../../pkg/fgdb/auditlog/auditlog.go#L78) | [`TestUpstreamAuditAlias`](../../../pkg/fgdb/auditlog/integration_test.go#L100) enables `sql.log.user_audit.reduced_config.enabled` and [`checkReducedAuditConfigCachesPerSession`](../../../pkg/fgdb/auditlog/integration_test.go#L248) checks the cache. |

## How the tests prove it

`TestUpstreamNamesShareOneValue` looks up `sql.log.user_audit` and
`sql.log.user_audit.reduced_config.enabled`. Each lookup returns the same
setting key as the matching `fgdb.` name, with the `fgdb.` name active and the
upstream name non-preferred. After a write to that key, both names read the
new value. The gate's default stays `false`, and the configuration and
reduced-configuration defaults stay empty and `false`.

`TestUpstreamNameValidationParity` requires the upstream configuration name to
be the same `*settings.StringSetting` as `fgdb.sql.log.user_audit`. It then
compares validation of a valid row, a parse error, a value over 65,536 bytes,
and a value over 1,000 non-empty rows. The error text and SQLSTATE match,
including SQLSTATE `53400` for both limits. A write through the key returned
by `settings.NameToKey` for `sql.log.user_audit` returns that same parse error.

`TestUpstreamAuditAlias` sets `sql.log.user_audit` on a real SQL server. With
the gate off, `SELECT 210` returns `210` and no `role_based_audit_event` is
emitted. With the gate on, the same statement emits one event for `test_role`.
`SHOW` of each alias returns the same value as `SHOW` of the `fgdb.` name.
Enabling `sql.log.user_audit.reduced_config.enabled` then runs the session-cache
checks: an existing session keeps its first decision, a new session uses the
updated rules, and turning the gate off stops events from the cached session.

`fgdb_audit` checks the same alias contract in SQL: default `SHOW` results,
the parse error, both limit errors and SQLSTATE `53400`, the alias notice, equal
`SHOW` results, no separate `SHOW CLUSTER SETTINGS` row for either alias, and
`SELECT 210` while the gate is off. Event absence is asserted by the Go test.

## Test evidence

The `fgdb_audit` fixture declares the `local` config and is registered by
[`TestLogic_fgdb_audit`](../../../pkg/sql/logictest/tests/local/generated_test.go#L844).
On the build host at head `8792062a` (Nov 22 2026), before the alias change,
both Bazel targets below passed.

| Command | Result |
| --- | --- |
| `bazel test //pkg/fgdb/auditlog:auditlog_test` | Passed at `8792062a` (Nov 22 2026), before this alias change. |
| `bazel test //pkg/sql/logictest/tests/local:local_test --test_filter=TestLogic_fgdb_audit` | Passed at `8792062a` (Nov 22 2026), before this alias change. |
| `gofmt -l pkg/fgdb/auditlog` | 2026-12-09. Exit 0. No files listed. |
| `go test -count=1 -timeout 180s ./pkg/fgdb/auditlog/` | 2026-12-09. Exit 1 during setup, before tests ran. `pkg/blobs/client.go` imports `pkg/blobs/blobspb`, which is not provided by the module. |
| `go vet ./pkg/fgdb/auditlog/` | 2026-12-09. Exit 1 with the same missing `pkg/blobs/blobspb` import. Vet did not analyze the alias change. |
| `go build -o /dev/null ./pkg/fgdb/auditlog/` | 2026-12-09. Did not finish a clean compile. Generated types are missing, including `SpatialObject`, isolation `Level`, `CommonEventDetails`, `reservedKeywords`, and `autoconfigpb.Task`. |

The alias tests have not been executed in this worktree. Bazel was not run here.
The Go integration test, once built, checks the absence of role-based events
both before enabling and after disabling the gate on a session with a cached
inclusive rule. The logictest asserts `SELECT 210` still returns `210` with
rules configured and the gate off. Event absence is asserted by the Go test.

## Limitations and differences

- FGDb provides the separate default-off feature gate. The preferred setting
  names use the `fgdb.` prefix. `sql.log.user_audit` and
  `sql.log.user_audit.reduced_config.enabled` are non-preferred aliases of
  those settings. `SHOW CLUSTER SETTINGS` lists the `fgdb.` name. `SET` or
  `SHOW` of an alias notices that name. The feature supports only the `ALL`
  and `NONE` filters.
- Known limitation: init panic in targets that link both registrations. The
  upstream-name aliases were approved by the maintainer on 2026-12-02. Any process
  that links both the FGDb registration and the upstream-name registration
  panics at init. `pkg/server/server_sql.go` blank-imports
  `pkg/fgdb/auditlog`, which registers `sql.log.user_audit` and
  `sql.log.user_audit.reduced_config.enabled` as non-preferred aliases.
  `pkg/ccl/auditloggingccl/audit_log_config.go` registers those same names
  with `settings.RegisterStringSetting`. That was checked by path search
  only; the `pkg/ccl` implementation was not read. `//pkg/ccl` lists
  `//pkg/ccl/auditloggingccl`, and `pkg/ccl/ccl_init.go` blank-imports it.
  The reviewer did not check these `pkg/ccl` statements, because
  `pkg/ccl` is outside the cleanroom boundary. Outside `pkg/ccl`,
  `docs/generated/settings/settings.html` lists `sql.log.user_audit` and
  `sql.log.user_audit.reduced_config.enabled`, generated by
  `//pkg/cmd/cockroach-short`, which links `//pkg/ccl`.
  The second registration panics in `checkNameFound`
  (`pkg/settings/registry.go`). The targets below fail at init. Options for
  removing the panic: (a) FGDb stops building those targets, (b) the alias
  is registered conditionally, or the `pkg/ccl`-side registration is
  removed by a separate Enterprise-free change, or (c) drop the aliases and
  keep the `fgdb.` names only, which would reverse the approved alias.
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
- The shipped `cockroach-oss` binary (`//pkg/cmd/cockroach-oss`), the
  auditlog unit tests (`//pkg/fgdb/auditlog:auditlog_test`), and the
  `fgdb_audit` logic test
  (`//pkg/sql/logictest/tests/local:local_test`) are unaffected.
  `pkg/cmd/cockroach-oss/BUILD.bazel` disallows imports under `pkg/ccl`, and
  `pkg/cmd/cockroach-oss/main.go` imports `pkg/cli` without `pkg/ccl`. The
  two tests depend on `//pkg/server` and do not depend on `//pkg/ccl`, so
  they register each name once. A text scan of the BUILD files outside
  `pkg/ccl` found no `//pkg/ccl` dependency in the transitive dependency
  closure of `//pkg/fgdb/auditlog:auditlog_test`,
  `//pkg/sql/logictest/tests/local:local_test`, or
  `//pkg/cmd/cockroach-oss:cockroach-oss_lib`. The only `//pkg/ccl` mention
  reached was a `__subpackages__` visibility entry on a test-data filegroup.
- Events use the OSS structured format and redaction behavior, with delivery
  through the existing log sinks. This feature adds no persistent audit store.
- Table-access audit and admin audit use their existing controls. The feature
  adds neither pgAudit compatibility nor a guarantee of CCL interoperability.
- Reduced configuration uses the OSS session cache. The feature makes no
  measured performance claim.

## Change log

- 2026-11-22, PAR-210 / PR #59. Documented the initial default-off feature, its
  FGDb settings, and the corresponding test evidence. Build-host conformance
  passed at `8792062a` (Nov 22 2026).
- 2026-12-09. Accepted `sql.log.user_audit` and
  `sql.log.user_audit.reduced_config.enabled` as aliases of the `fgdb.`
  settings, as approved on 2026-12-02. Local `gofmt` was clean. `go test` and
  `go vet` did not run the tests because generated sources are absent.
- 2026-12-09. Documented the init panic for every verified target that links
  both the `pkg/ccl` upstream-name registration and the `pkg/server` FGDb
  registration, as a known limitation. The alias itself remains approved
  (2026-12-02).
