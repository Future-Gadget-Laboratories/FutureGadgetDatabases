// Copyright 2026 Future Gadget Laboratories
// Use of this source code is governed by the Apache License, Version 2.0
// that can be found in the LICENSE file.

// Package auditlog installs FGDb's gated role-based SQL audit settings.
// See docs/fgdb/features/role-audit-log.md.
package auditlog

import (
	"context"
	"strings"

	"github.com/cockroachdb/cockroach/pkg/fgdb/gate"
	"github.com/cockroachdb/cockroach/pkg/settings"
	"github.com/cockroachdb/cockroach/pkg/settings/cluster"
	"github.com/cockroachdb/cockroach/pkg/sql/auditlogging"
	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgcode"
	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgerror"
	"github.com/cockroachdb/cockroach/pkg/util/log"
	"github.com/cockroachdb/cockroach/pkg/util/uuid"
)

const (
	maxUserAuditConfigBytes = 64 << 10
	maxUserAuditConfigRows  = 1000

	// userAuditSettingName is the preferred name and the persisted key.
	// userAuditAliasName is the upstream name for that same setting.
	// See docs/fgdb/features/role-audit-log.md.
	userAuditSettingName     = "fgdb.sql.log.user_audit"
	userAuditAliasName       = "sql.log.user_audit"
	reducedConfigSettingName = "fgdb.sql.log.user_audit.reduced_config.enabled"
	reducedConfigAliasName   = "sql.log.user_audit.reduced_config.enabled"
)

// See docs/fgdb/features/role-audit-log.md.
var enabled = func() *settings.BoolSetting {
	name, err := gate.SettingName("role_audit_log")
	if err != nil {
		panic(err)
	}
	return settings.RegisterBoolSetting(settings.ApplicationLevel, settings.InternalKey(name),
		"enable FGDb role-based SQL audit logging", false, settings.WithPublic)
}()

// See docs/fgdb/features/role-audit-log.md.
//
// userAudit stores one configuration under userAuditSettingName.
// userAuditAliasName is a non-preferred alias of that key: SET and SHOW of
// either name read and write the same value. The fgdb name stays preferred,
// so SHOW CLUSTER SETTINGS lists it and the upstream name notices the alias.
var userAudit = settings.RegisterStringSetting(
	settings.ApplicationLevel, userAuditSettingName,
	"ordered user or role and ALL/NONE statement filters for FGDb SQL audit logging", "",
	settings.WithPublic,
	settings.WithRetiredName(userAuditAliasName),
	settings.WithValidateString(func(_ *settings.Values, value string) error {
		_, err := parseUserAuditConfig(value)
		return err
	}),
)

// See docs/fgdb/features/role-audit-log.md.
//
// reducedConfig stores one boolean under reducedConfigSettingName.
// reducedConfigAliasName is a non-preferred alias of that key.
var reducedConfig = settings.RegisterBoolSetting(
	settings.ApplicationLevel, reducedConfigSettingName,
	"cache the matching FGDb audit rule at the first audited SQL event per session", false,
	settings.WithPublic,
	settings.WithRetiredName(reducedConfigAliasName),
)

func init() {
	auditlogging.UserAuditEnabled = func(st *cluster.Settings, _ uuid.UUID) bool {
		return enabled.Get(&st.SV) && userAudit.Get(&st.SV) != ""
	}
	auditlogging.UserAuditReducedConfigEnabled = func(sv *settings.Values) bool {
		return reducedConfig.Get(sv)
	}
	auditlogging.ConfigureRoleBasedAuditClusterSettings = configure
}

func configure(
	ctx context.Context, acl *auditlogging.AuditConfigLock, _ *cluster.Settings, sv *settings.Values,
) {
	reload := func(ctx context.Context) {
		// Read the setting under the same lock as publication so concurrent
		// callbacks cannot publish an older snapshot after a newer one.
		acl.Lock()
		err := applyConfig(acl, userAudit.Get(sv))
		acl.Unlock()
		if err != nil {
			// Parser errors can contain user-supplied role names. Do not log the
			// error or the raw setting; report the failure without exposing either.
			log.Warningf(ctx, "invalid %s; retaining previous audit configuration", userAuditSettingName)
		}
	}
	// Register before the initial read to avoid missing a concurrent change.
	userAudit.SetOnChange(sv, reload)
	reload(ctx)
}

// applyConfig replaces only successfully parsed configurations. The caller must
// hold acl's write lock, including while obtaining the current setting value.
func applyConfig(acl *auditlogging.AuditConfigLock, value string) error {
	config, err := parseUserAuditConfig(value)
	if err != nil {
		return err
	}
	acl.Config = config
	return nil
}

func parseUserAuditConfig(value string) (*auditlogging.AuditConfig, error) {
	if len(value) > maxUserAuditConfigBytes {
		return nil, pgerror.Newf(pgcode.ConfigurationLimitExceeded,
			"%s exceeds the limit of %d bytes", userAuditSettingName, maxUserAuditConfigBytes)
	}

	// Bound the ordered scan performed for each eligible statement.
	rows := 0
	for remaining := value; remaining != ""; {
		var line string
		line, remaining, _ = strings.Cut(remaining, "\n")
		if strings.TrimSpace(line) == "" {
			continue
		}
		rows++
		if rows > maxUserAuditConfigRows {
			return nil, pgerror.Newf(pgcode.ConfigurationLimitExceeded,
				"%s exceeds the limit of %d non-empty rows", userAuditSettingName, maxUserAuditConfigRows)
		}
	}
	return auditlogging.Parse(value)
}
