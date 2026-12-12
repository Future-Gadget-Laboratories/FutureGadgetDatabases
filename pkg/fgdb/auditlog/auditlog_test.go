// Copyright 2026 Future Gadget Laboratories
// Use of this source code is governed by the Apache License, Version 2.0
// that can be found in the LICENSE file.

package auditlog

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/cockroachdb/cockroach/pkg/security/username"
	"github.com/cockroachdb/cockroach/pkg/settings"
	"github.com/cockroachdb/cockroach/pkg/settings/cluster"
	"github.com/cockroachdb/cockroach/pkg/sql/auditlogging"
	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgcode"
	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgerror"
	"github.com/cockroachdb/cockroach/pkg/util/uuid"
)

const (
	testRole            = "test_role"
	testUser            = "audit_user"
	allRole             = "all"
	auditAllConfig      = "ALL ALL"
	emptyAuditConfig    = ""
	includedAuditConfig = "test_role ALL\nALL NONE"

	invalidFilterConfig = "test_role SELECT"
	encodedFalse        = "false"
	encodedTrue         = "true"
)

const (
	userAuditByteLimit = 64 << 10
	userAuditRowLimit  = 1000
)

func TestSettingNamesAndDefaults(t *testing.T) {
	st := cluster.MakeTestingClusterSettings()
	for _, tc := range []struct {
		name  settings.SettingName
		value string
	}{
		{"fgdb.role_audit_log.enabled", encodedFalse},
		{"fgdb.sql.log.user_audit", emptyAuditConfig},
		{"fgdb.sql.log.user_audit.reduced_config.enabled", encodedFalse},
	} {
		t.Run(string(tc.name), func(t *testing.T) {
			setting, ok, _ := settings.LookupForLocalAccess(tc.name, true)
			if !ok {
				t.Fatalf("setting %s is not registered", tc.name)
			}
			if setting.EncodedDefault() != tc.value || setting.Encoded(&st.SV) != tc.value {
				t.Fatalf("default=%q current=%q, want %q", setting.EncodedDefault(), setting.Encoded(&st.SV), tc.value)
			}
			if setting.Class() != settings.ApplicationLevel {
				t.Fatalf("class=%v, want ApplicationLevel", setting.Class())
			}
			if setting.Visibility() != settings.Public {
				t.Fatalf("visibility=%v, want Public", setting.Visibility())
			}
		})
	}
}

func TestValidation(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		valid        bool
	}{
		{"empty", emptyAuditConfig, true},
		{"ordered rows", includedAuditConfig, true},
		{"missing filter", testRole, false},
		{"invalid filter", "test_role SELECT", false},
		{"extra field", "test_role ALL extra", false},
		{"duplicate role", "test_role ALL\ntest_role NONE", false},
		{"reserved role", "public ALL", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := cluster.MakeTestingClusterSettings()
			err := settings.NewUpdater(&st.SV).Set(context.Background(), userAudit.InternalKey(), settings.EncodedValue{Value: tc.config, Type: "s"})
			if (err == nil) != tc.valid {
				t.Fatalf("validation error=%v, valid=%t", err, tc.valid)
			}
		})
	}
}

func TestUserAuditConfigLimits(t *testing.T) {
	roleRow := testRole + " ALL"
	atRowLimit := makeUserAuditRows(userAuditRowLimit)
	atByteLimit := roleRow + strings.Repeat(" ", userAuditByteLimit-len(roleRow))
	for _, tc := range []struct {
		name, config, wantLimit string
	}{
		{"exact row limit with blank lines", "\n \t\r\n" + atRowLimit, ""},
		{"over row limit", makeUserAuditRows(userAuditRowLimit + 1), "1000 non-empty rows"},
		{"over row limit with duplicate role", atRowLimit + testRole + "_0 ALL", "1000 non-empty rows"},
		{"exact byte limit", atByteLimit, ""},
		{"over byte limit", atByteLimit + " ", "65536 bytes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := cluster.MakeTestingClusterSettings()
			err := userAudit.Validate(&st.SV, tc.config)
			if tc.wantLimit != "" {
				assertUserAuditLimitError(t, err, tc.wantLimit)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func assertUserAuditLimitError(t *testing.T, err error, wantLimit string) {
	t.Helper()
	if err == nil {
		t.Fatal("oversized configuration was accepted")
	}
	if code := pgerror.GetPGCode(err); code != pgcode.ConfigurationLimitExceeded {
		t.Errorf("SQLSTATE = %s, want %s", code, pgcode.ConfigurationLimitExceeded)
	}
	if strings.Contains(err.Error(), testRole) {
		t.Error("limit error exposed the submitted role")
	}
	if !strings.Contains(err.Error(), wantLimit) {
		t.Errorf("limit error did not name the limit %q", wantLimit)
	}
}

func makeUserAuditRows(count int) string {
	var config strings.Builder
	for i := 0; i < count; i++ {
		config.WriteString(fmt.Sprintf("%s_%d ALL\n", testRole, i))
	}
	return config.String()
}

func TestHookSemantics(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		gate   bool
		config string
		want   bool
	}{
		{"disabled empty", false, emptyAuditConfig, false},
		{"disabled configured", false, auditAllConfig, false},
		{"enabled empty", true, emptyAuditConfig, false},
		{"enabled configured", true, auditAllConfig, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := cluster.MakeTestingClusterSettings()
			enabled.Override(ctx, &st.SV, tc.gate)
			userAudit.Override(ctx, &st.SV, tc.config)
			if got := auditlogging.UserAuditEnabled(st, uuid.Nil); got != tc.want {
				t.Fatalf("enabled=%t, want %t", got, tc.want)
			}
			for _, reduced := range []bool{false, true} {
				reducedConfig.Override(ctx, &st.SV, reduced)
				if got := auditlogging.UserAuditReducedConfigEnabled(&st.SV); got != reduced {
					t.Fatalf("reduced=%t, want %t", got, reduced)
				}
			}
		})
	}
}

func TestConfigureAndOnChange(t *testing.T) {
	ctx := context.Background()
	st := cluster.MakeTestingClusterSettings()
	userAudit.Override(ctx, &st.SV, includedAuditConfig)
	acl := &auditlogging.AuditConfigLock{Config: auditlogging.EmptyAuditConfig()}
	auditlogging.ConfigureRoleBasedAuditClusterSettings(ctx, acl, st, &st.SV)
	role := username.MakeSQLUsernameFromPreNormalizedString(testRole)
	user := username.MakeSQLUsernameFromPreNormalizedString(testUser)
	roles := map[username.SQLUsername]bool{role: false}
	assertMatch(t, acl, roles, user, testRole, true)
	userAudit.Override(ctx, &st.SV, "ALL NONE")
	assertMatch(t, acl, roles, user, allRole, false)
	userAudit.Override(ctx, &st.SV, emptyAuditConfig)
	if got := acl.GetMatchingAuditSetting(roles, user); got != nil {
		t.Fatalf("empty config matched %v", got)
	}
}

func TestBadRuntimeConfigKeepsPrevious(t *testing.T) {
	acl := &auditlogging.AuditConfigLock{Config: auditlogging.EmptyAuditConfig()}
	// Exercise the runtime application boundary directly: settings validation
	// normally prevents an invalid value from reaching the change callback.
	acl.Lock()
	if err := applyConfig(acl, auditAllConfig); err != nil {
		acl.Unlock()
		t.Fatal(err)
	}
	previous := acl.Config
	err := applyConfig(acl, "ALL invalid")
	retained := acl.Config == previous
	acl.Unlock()
	if err == nil {
		t.Fatal("invalid runtime config succeeded")
	}
	if !retained {
		t.Fatal("invalid runtime config replaced previous configuration")
	}
	assertMatch(t, acl, nil, username.RootUserName(), allRole, true)
}

func TestOversizedRuntimeConfigKeepsPrevious(t *testing.T) {
	acl := &auditlogging.AuditConfigLock{Config: auditlogging.EmptyAuditConfig()}
	acl.Lock()
	defer acl.Unlock()
	if err := applyConfig(acl, auditAllConfig); err != nil {
		t.Fatal(err)
	}
	previous := acl.Config
	oversized := auditAllConfig + strings.Repeat(" ", userAuditByteLimit)
	err := applyConfig(acl, oversized)
	if code := pgerror.GetPGCode(err); code != pgcode.ConfigurationLimitExceeded {
		t.Errorf("SQLSTATE = %s, want %s", code, pgcode.ConfigurationLimitExceeded)
	}
	if acl.Config != previous {
		t.Error("oversized runtime config replaced previous configuration")
	}
}

func TestMatchingRules(t *testing.T) {
	user := username.MakeSQLUsernameFromPreNormalizedString(testUser)
	role := username.MakeSQLUsernameFromPreNormalizedString(testRole)
	for _, tc := range []struct {
		name, config, role string
		include            bool
	}{
		{"first match wins", "test_role NONE\naudit_user ALL\nALL ALL", testRole, false},
		{"username first", "audit_user ALL\ntest_role NONE", testUser, true},
		{"ALL role row", "ALL ALL\ntest_role NONE", allRole, true},
		{"NONE filter", "ALL NONE", allRole, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := cluster.MakeTestingClusterSettings()
			userAudit.Override(context.Background(), &st.SV, tc.config)
			acl := &auditlogging.AuditConfigLock{Config: auditlogging.EmptyAuditConfig()}
			auditlogging.ConfigureRoleBasedAuditClusterSettings(context.Background(), acl, st, &st.SV)
			assertMatch(t, acl, map[username.SQLUsername]bool{role: false}, user, tc.role, tc.include)
		})
	}
}

func TestUpstreamNamesShareOneValue(t *testing.T) {
	ctx := context.Background()
	st := cluster.MakeTestingClusterSettings()
	assertAliasOf(t, st, userAuditSettingName, userAuditAliasName, emptyAuditConfig)
	assertAliasOf(t, st, reducedConfigSettingName, reducedConfigAliasName, encodedFalse)

	gate, ok, status := settings.LookupForLocalAccess("fgdb.role_audit_log.enabled", true)
	if !ok || status != settings.NameActive {
		t.Fatalf("gate lookup ok=%t status=%v", ok, status)
	}
	if gate.EncodedDefault() != encodedFalse || gate.Encoded(&st.SV) != encodedFalse {
		t.Fatalf("gate default=%q current=%q, want false", gate.EncodedDefault(), gate.Encoded(&st.SV))
	}

	if err := settings.NewUpdater(&st.SV).Set(ctx, userAudit.InternalKey(), settings.EncodedValue{
		Value: auditAllConfig, Type: "s",
	}); err != nil {
		t.Fatal(err)
	}
	assertEncodedSetting(t, st, userAuditSettingName, auditAllConfig)
	assertEncodedSetting(t, st, userAuditAliasName, auditAllConfig)

	if err := settings.NewUpdater(&st.SV).Set(ctx, reducedConfig.InternalKey(), settings.EncodedValue{
		Value: encodedTrue, Type: "b",
	}); err != nil {
		t.Fatal(err)
	}
	assertEncodedSetting(t, st, reducedConfigSettingName, encodedTrue)
	assertEncodedSetting(t, st, reducedConfigAliasName, encodedTrue)
}

func TestUpstreamNameValidationParity(t *testing.T) {
	st := cluster.MakeTestingClusterSettings()
	alias := lookupStringSetting(t, userAuditAliasName)
	if alias != userAudit {
		t.Fatal("sql.log.user_audit does not resolve to the fgdb user audit setting")
	}
	roleRow := testRole + " ALL"
	atByteLimit := roleRow + strings.Repeat(" ", userAuditByteLimit-len(roleRow))
	for _, tc := range []struct {
		name, config, wantCode string
	}{
		{"valid", includedAuditConfig, ""},
		{"parse error", invalidFilterConfig, pgcode.ConfigFile.String()},
		{"over byte limit", atByteLimit + " ", pgcode.ConfigurationLimitExceeded.String()},
		{"over row limit", makeUserAuditRows(userAuditRowLimit + 1), pgcode.ConfigurationLimitExceeded.String()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := alias.Validate(&st.SV, tc.config)
			want := userAudit.Validate(&st.SV, tc.config)
			assertSameAuditValidation(t, got, want, tc.wantCode)
		})
	}

	ctx := context.Background()
	key, found, status := settings.NameToKey(userAuditAliasName)
	if !found || status != settings.NameRetired || key != userAudit.InternalKey() {
		t.Fatalf("NameToKey key=%s found=%t status=%v", key, found, status)
	}
	err := settings.NewUpdater(&st.SV).Set(ctx, key, settings.EncodedValue{
		Value: invalidFilterConfig, Type: "s",
	})
	direct := userAudit.Validate(&st.SV, invalidFilterConfig)
	assertSameAuditValidation(t, err, direct, pgcode.ConfigFile.String())
}

func assertAliasOf(
	t *testing.T, st *cluster.Settings, canonical, alias, want string,
) {
	t.Helper()
	primary, primaryStatus := lookupSetting(t, canonical)
	other, otherStatus := lookupSetting(t, alias)
	if primaryStatus != settings.NameActive || otherStatus != settings.NameRetired {
		t.Fatalf("status canonical=%v alias=%v", primaryStatus, otherStatus)
	}
	if primary.InternalKey() != other.InternalKey() || other.Name() != primary.Name() {
		t.Fatalf("key %s/%s name %s/%s", primary.InternalKey(), other.InternalKey(), primary.Name(), other.Name())
	}
	if string(primary.Name()) != canonical {
		t.Fatalf("preferred name=%s, want %s", primary.Name(), canonical)
	}
	if primary.Class() != settings.ApplicationLevel || other.Class() != settings.ApplicationLevel {
		t.Fatalf("class canonical=%v alias=%v", primary.Class(), other.Class())
	}
	if primary.Visibility() != settings.Public || other.Visibility() != settings.Public {
		t.Fatalf("visibility canonical=%v alias=%v", primary.Visibility(), other.Visibility())
	}
	assertEncodedSetting(t, st, canonical, want)
	assertEncodedSetting(t, st, alias, want)
	if primary.EncodedDefault() != want || other.EncodedDefault() != want {
		t.Fatalf("default canonical=%q alias=%q, want %q", primary.EncodedDefault(), other.EncodedDefault(), want)
	}
}

func lookupSetting(t *testing.T, name string) (settings.NonMaskedSetting, settings.NameStatus) {
	t.Helper()
	setting, ok, status := settings.LookupForLocalAccess(settings.SettingName(name), true)
	if !ok {
		t.Fatalf("setting %s is not registered", name)
	}
	return setting, status
}

func lookupStringSetting(t *testing.T, name string) *settings.StringSetting {
	t.Helper()
	setting, _ := lookupSetting(t, name)
	stringSetting, ok := setting.(*settings.StringSetting)
	if !ok {
		t.Fatalf("setting %s has type %T", name, setting)
	}
	return stringSetting
}

func assertEncodedSetting(t *testing.T, st *cluster.Settings, name, want string) {
	t.Helper()
	setting, _ := lookupSetting(t, name)
	if got := setting.Encoded(&st.SV); got != want {
		t.Fatalf("%s=%q, want %q", name, got, want)
	}
}

func assertSameAuditValidation(t *testing.T, got, want error, wantCode string) {
	t.Helper()
	if (got == nil) != (want == nil) {
		t.Fatalf("alias err=%v, canonical err=%v", got, want)
	}
	if got == nil {
		if wantCode != "" {
			t.Fatalf("accepted configuration, want SQLSTATE %s", wantCode)
		}
		return
	}
	if got.Error() != want.Error() {
		t.Fatalf("alias error %q, canonical %q", got.Error(), want.Error())
	}
	gotCode := pgerror.GetPGCode(got).String()
	wantErrCode := pgerror.GetPGCode(want).String()
	if gotCode != wantErrCode {
		t.Fatalf("SQLSTATE alias=%s canonical=%s", gotCode, wantErrCode)
	}
	if wantCode != "" && gotCode != wantCode {
		t.Fatalf("SQLSTATE=%s, want %s", gotCode, wantCode)
	}
}

func assertMatch(t *testing.T, acl *auditlogging.AuditConfigLock, roles map[username.SQLUsername]bool, user username.SQLUsername, role string, include bool) {
	t.Helper()
	got := acl.GetMatchingAuditSetting(roles, user)
	if got == nil {
		t.Fatal("no matching audit setting")
	}
	if got.Role.Normalized() != role || got.IncludeStatements != include {
		t.Fatalf("matched role=%s include=%t, want role=%s include=%t", got.Role.Normalized(), got.IncludeStatements, role, include)
	}
}
