// Copyright 2022 The Cockroach Authors.
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

package jobsauth_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/cockroachdb/cockroach/pkg/jobs/jobsauth"
	"github.com/cockroachdb/cockroach/pkg/jobs/jobspb"
	"github.com/cockroachdb/cockroach/pkg/security/username"
	"github.com/cockroachdb/cockroach/pkg/sql/catalog/descpb"
	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgcode"
	"github.com/cockroachdb/cockroach/pkg/sql/pgwire/pgerror"
	"github.com/cockroachdb/cockroach/pkg/sql/privilege"
	"github.com/cockroachdb/cockroach/pkg/sql/roleoption"
	"github.com/cockroachdb/cockroach/pkg/sql/syntheticprivilege"
	"github.com/stretchr/testify/assert"
)

type userPrivilege struct {
	privilege.Kind
	privilege.ObjectType
}

var viewJobGlobalPrivilege = userPrivilege{privilege.VIEWJOB, privilege.Global}

var controlJobGlobalPrivilege = userPrivilege{privilege.CONTROLJOB, privilege.Global}

type testAuthAccessor struct {
	user username.SQLUsername

	// set of role options that the user has
	roleOptions map[roleoption.Option]struct{}

	// set of privileges that the user has
	userPrivileges map[userPrivilege]struct{}

	// set of all usernames who are admins
	admins map[string]struct{}
}

var _ jobsauth.AuthorizationAccessor = &testAuthAccessor{}

func (*testAuthAccessor) CheckPrivilegeForTableID(
	context.Context, descpb.ID, privilege.Kind,
) error {
	return pgerror.New(pgcode.InsufficientPrivilege, "foo")
}

// HasPrivilege is only implemented for the target user.
func (a *testAuthAccessor) HasPrivilege(
	ctx context.Context,
	privilegeObject privilege.Object,
	privilegeKind privilege.Kind,
	sqlUsername username.SQLUsername,
) (bool, error) {
	if sqlUsername != a.user {
		panic(fmt.Sprintf("testAuthAccessor does not implement HasPrivilege for user %s", sqlUsername))
	}
	_, ok := a.userPrivileges[userPrivilege{privilegeKind, privilegeObject.GetObjectType()}]
	if ok {
		return true, nil
	}
	return false, nil
}

func (a *testAuthAccessor) HasRoleOption(
	_ context.Context, roleOption roleoption.Option,
) (bool, error) {
	_, ok := a.roleOptions[roleOption]
	return ok, nil
}

func (a *testAuthAccessor) UserHasAdminRole(
	_ context.Context, user username.SQLUsername,
) (bool, error) {
	_, ok := a.admins[user.Normalized()]
	return ok, nil
}

func (a *testAuthAccessor) HasAdminRole(ctx context.Context) (bool, error) {
	_, ok := a.admins[a.user.Normalized()]
	return ok, nil
}

func (a *testAuthAccessor) HasGlobalPrivilegeOrRoleOption(
	ctx context.Context, privilege privilege.Kind,
) (bool, error) {
	ok, err := a.HasPrivilege(ctx, syntheticprivilege.GlobalPrivilegeObject, privilege, a.User())
	if err != nil {
		return false, err
	}
	if ok {
		return true, nil
	}
	maybeRoleOptionName := string(privilege.DisplayName())
	if roleOption, ok := roleoption.ByName[maybeRoleOptionName]; ok {
		return a.HasRoleOption(ctx, roleOption)
	}
	return false, nil
}

func (a *testAuthAccessor) User() username.SQLUsername {
	return a.user
}

func makeJobPayload(owner string) *jobspb.Payload {
	return &jobspb.Payload{
		Details:       jobspb.WrapPayloadDetails(jobspb.SchemaChangeDetails{}),
		UsernameProto: username.MakeSQLUsernameFromPreNormalizedString(owner).EncodeProto(),
	}
}

func TestAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name string

		user           username.SQLUsername
		roleOptions    map[roleoption.Option]struct{}
		userPrivileges map[userPrivilege]struct{}
		admins         map[string]struct{}

		payload     *jobspb.Payload
		accessLevel jobsauth.AccessLevel
		userErr     error
	}{
		{
			name: "controljob-role-option-sufficient-for-non-admin-jobs",

			user: username.MakeSQLUsernameFromPreNormalizedString("user1"),
			roleOptions: map[roleoption.Option]struct{}{
				roleoption.CONTROLJOB: {},
			},
			admins:      map[string]struct{}{},
			payload:     makeJobPayload("user2"),
			accessLevel: jobsauth.ControlAccess,
		},
		{
			name: "controljob-role-option-sufficient-to-view-admin-jobs",
			user: username.MakeSQLUsernameFromPreNormalizedString("user1"),
			roleOptions: map[roleoption.Option]struct{}{
				roleoption.CONTROLJOB: {},
			},
			admins:      map[string]struct{}{"user2": {}},
			payload:     makeJobPayload("user2"),
			accessLevel: jobsauth.ViewAccess,
		},
		{
			name:        "users-access-their-own-jobs",
			user:        username.MakeSQLUsernameFromPreNormalizedString("user1"),
			roleOptions: map[roleoption.Option]struct{}{},
			admins:      map[string]struct{}{},
			payload:     makeJobPayload("user1"),
			accessLevel: jobsauth.ViewAccess,
		},
		{
			name:        "users-cannot-control-their-own-jobs",
			user:        username.MakeSQLUsernameFromPreNormalizedString("user1"),
			roleOptions: map[roleoption.Option]struct{}{},
			admins:      map[string]struct{}{},
			payload:     makeJobPayload("user1"),
			accessLevel: jobsauth.ControlAccess,
			userErr:     pgerror.New(pgcode.InsufficientPrivilege, "foo"),
		},
		{
			name:        "admins-control-admin-jobs",
			user:        username.MakeSQLUsernameFromPreNormalizedString("user1"),
			roleOptions: map[roleoption.Option]struct{}{},
			admins:      map[string]struct{}{"user2": {}, "user1": {}},
			payload:     makeJobPayload("user2"),
			accessLevel: jobsauth.ControlAccess,
		},
		{
			name:   "viewjob-required-for-read-access",
			user:   username.MakeSQLUsernameFromPreNormalizedString("user1"),
			admins: map[string]struct{}{},

			payload:     makeJobPayload("user2"),
			accessLevel: jobsauth.ViewAccess,
			userErr:     pgerror.New(pgcode.InsufficientPrivilege, "foo"),
		},
		{
			name:           "viewjob-allows-read-access",
			user:           username.MakeSQLUsernameFromPreNormalizedString("user1"),
			userPrivileges: map[userPrivilege]struct{}{viewJobGlobalPrivilege: {}},
			admins:         map[string]struct{}{},

			payload:     makeJobPayload("user2"),
			accessLevel: jobsauth.ViewAccess,
		},
		{
			name:           "viewjob-disallows-control-access",
			user:           username.MakeSQLUsernameFromPreNormalizedString("user1"),
			userPrivileges: map[userPrivilege]struct{}{viewJobGlobalPrivilege: {}},
			admins:         map[string]struct{}{},

			payload:     makeJobPayload("user2"),
			accessLevel: jobsauth.ControlAccess,
			userErr:     pgerror.New(pgcode.InsufficientPrivilege, "foo"),
		},
		{
			name: "controljob-system-privilege-sufficient-for-non-admin-jobs",

			user: username.MakeSQLUsernameFromPreNormalizedString("user1"),
			userPrivileges: map[userPrivilege]struct{}{
				controlJobGlobalPrivilege: {},
			},
			admins:      map[string]struct{}{},
			payload:     makeJobPayload("user2"),
			accessLevel: jobsauth.ControlAccess,
		},
		{
			name: "controljob-system-privilege-sufficient-to-view-admin-jobs",
			user: username.MakeSQLUsernameFromPreNormalizedString("user1"),
			userPrivileges: map[userPrivilege]struct{}{
				controlJobGlobalPrivilege: {},
			},
			admins:      map[string]struct{}{"user2": {}},
			payload:     makeJobPayload("user2"),
			accessLevel: jobsauth.ViewAccess,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testAuth := &testAuthAccessor{
				user:           tc.user,
				roleOptions:    tc.roleOptions,
				userPrivileges: tc.userPrivileges,
				admins:         tc.admins,
			}

			ctx := context.Background()
			err := jobsauth.Authorize(ctx, testAuth, 0, tc.payload, tc.accessLevel)
			assert.Equal(t, pgerror.GetPGCode(tc.userErr), pgerror.GetPGCode(err))
		})
	}
}
