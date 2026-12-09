/*
 * Copyright (c) 2026. Abstrium SAS <team (at) pydio.com>
 * This file is part of Pydio Cells.
 *
 * Pydio Cells is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * Pydio Cells is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with Pydio Cells.  If not, see <http://www.gnu.org/licenses/>.
 *
 * The latest code can be found at <https://pydio.com>.
 */

// Package rest_test exercises the PutUser/PutRoles hardening added to idm/user/rest
// (non-admin group-move restriction, non-admin user-creation group restriction, and the
// checkCanAssignRoles teamsOnly/role-existence checks), using the repo's standard
// mock-gRPC idm services (common/server/stubs/idmtest) and restful test harness
// (common/server/stubs/resttest), same pattern as idm/share/rest/integration_test.go.
package rest_test

import (
	"context"
	"log"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/pydio/cells/v4/common"
	"github.com/pydio/cells/v4/common/auth/claim"
	grpc2 "github.com/pydio/cells/v4/common/client/grpc"
	"github.com/pydio/cells/v4/common/proto/idm"
	service2 "github.com/pydio/cells/v4/common/proto/service"
	"github.com/pydio/cells/v4/common/runtime"
	"github.com/pydio/cells/v4/common/server/stubs/idmtest"
	"github.com/pydio/cells/v4/common/server/stubs/resttest"
	_ "github.com/pydio/cells/v4/common/utils/cache/gocache"
	restpkg "github.com/pydio/cells/v4/idm/user/rest"

	. "github.com/smartystreets/goconvey/convey"
)

// Fixed test fixture uuids, used across the Convey cases below.
const (
	uAdmin             = "u-admin"
	uAlice             = "u-alice"             // non-admin/standard, GroupPath /alice-group
	uBobMove           = "u-bob-move"           // editable by anyone, used for the group-move test
	uCarolRoleMissing  = "u-carol-role-missing" // target for "adding nonexistent role" case
	uCarolNonTeam      = "u-carol-non-team"     // target for "non-WRITE caller, non-team role" case
	uCarolTeamOk       = "u-carol-team-ok"      // target for "non-WRITE caller, team role" case
	uCarolLoginMismatch = "u-carol-login-mismatch"

	rRoleA    = "r-role-a"    // plain role, WRITE restricted to admins
	rTeamRole = "r-team-role" // IsTeam role, WRITE open to anyone
)

func allowPolicy(resource string, action service2.ResourcePolicyAction, subject string) *service2.ResourcePolicy {
	return &service2.ResourcePolicy{Resource: resource, Action: action, Subject: subject, Effect: service2.ResourcePolicy_allow}
}

func TestMain(m *testing.M) {

	v := viper.New()
	v.SetDefault(runtime.KeyCache, "pm://")
	v.SetDefault(runtime.KeyShortCache, "pm://")
	runtime.SetRuntime(v)

	users := []*idm.User{
		{
			Uuid: uAdmin, Login: "admin", GroupPath: "/",
			Attributes: map[string]string{idm.UserAttrProfile: common.PydioProfileAdmin},
			Policies: []*service2.ResourcePolicy{
				allowPolicy(uAdmin, service2.ResourcePolicyAction_WRITE, "profile:"+common.PydioProfileAdmin),
				allowPolicy(uAdmin, service2.ResourcePolicyAction_READ, "*"),
			},
		},
		{
			Uuid: uAlice, Login: "alice", GroupPath: "/alice-group",
			Attributes: map[string]string{idm.UserAttrProfile: common.PydioProfileStandard},
			Policies: []*service2.ResourcePolicy{
				allowPolicy(uAlice, service2.ResourcePolicyAction_WRITE, "user:alice"),
				allowPolicy(uAlice, service2.ResourcePolicyAction_READ, "*"),
			},
		},
		{
			Uuid: uBobMove, Login: "bobmove", GroupPath: "/bobmove-group",
			Attributes: map[string]string{idm.UserAttrProfile: common.PydioProfileStandard},
			Policies: []*service2.ResourcePolicy{
				// Anyone can WRITE (edit) this user, so we isolate the group-move check itself.
				allowPolicy(uBobMove, service2.ResourcePolicyAction_WRITE, "*"),
				allowPolicy(uBobMove, service2.ResourcePolicyAction_READ, "*"),
			},
		},
	}
	for _, login := range []string{"carol-role-missing", "carol-non-team", "carol-team-ok", "carol-login-mismatch"} {
		uuidByLogin := map[string]string{
			"carol-role-missing":   uCarolRoleMissing,
			"carol-non-team":       uCarolNonTeam,
			"carol-team-ok":        uCarolTeamOk,
			"carol-login-mismatch": uCarolLoginMismatch,
		}
		uu := uuidByLogin[login]
		users = append(users, &idm.User{
			Uuid: uu, Login: login, GroupPath: "/carol-group",
			Attributes: map[string]string{idm.UserAttrProfile: common.PydioProfileStandard},
			Policies: []*service2.ResourcePolicy{
				// Only admins (or carol herself) have WRITE: a standard caller like alice
				// has no WRITE here, which is exactly the "teamsOnly" condition.
				allowPolicy(uu, service2.ResourcePolicyAction_WRITE, "profile:"+common.PydioProfileAdmin),
				allowPolicy(uu, service2.ResourcePolicyAction_READ, "*"),
			},
		})
	}

	roles := []*idm.Role{
		{
			Uuid: rRoleA, Label: "RoleA",
			Policies: []*service2.ResourcePolicy{
				allowPolicy(rRoleA, service2.ResourcePolicyAction_WRITE, "profile:"+common.PydioProfileAdmin),
				allowPolicy(rRoleA, service2.ResourcePolicyAction_READ, "*"),
			},
		},
		{
			Uuid: rTeamRole, Label: "TeamRole", IsTeam: true,
			Policies: []*service2.ResourcePolicy{
				allowPolicy(rTeamRole, service2.ResourcePolicyAction_WRITE, "*"),
				allowPolicy(rTeamRole, service2.ResourcePolicyAction_READ, "*"),
			},
		},
	}

	us, er := idmtest.NewUsersService(users...)
	if er != nil {
		log.Fatal(er)
	}
	grpc2.RegisterMock(common.ServiceUser, us)

	rs, er := idmtest.NewRolesService(roles...)
	if er != nil {
		log.Fatal(er)
	}
	grpc2.RegisterMock(common.ServiceRole, rs)

	as, er := idmtest.NewACLService()
	if er != nil {
		log.Fatal(er)
	}
	grpc2.RegisterMock(common.ServiceAcl, as)

	m.Run()
}

// ctxFor builds a context carrying claim.Claims for the given test user, as the REST
// layer's permissions.FindUserNameInContext / auth.SubjectsForResourcePolicyQuery expect.
func ctxFor(login, groupPath, profile string) context.Context {
	return context.WithValue(context.Background(), claim.ContextKey, claim.Claims{
		Name: login, GroupPath: groupPath, Profile: profile,
	})
}

// TestPutUserGroupMoveRestriction covers plan Task 3.2: a non-admin cannot move an
// existing user to a different group via PutUser, even if she can otherwise edit the user.
func TestPutUserGroupMoveRestriction(t *testing.T) {
	h := restpkg.NewUserHandler(context.Background())

	Convey("A non-admin PUT with a different GroupPath than the existing user is rejected (403)", t, func() {
		ctx := ctxFor("alice", "/alice-group", common.PydioProfileStandard)
		payload := &idm.User{
			Uuid:      uBobMove,
			Login:     "bobmove",
			GroupPath: "/some-other-group",
		}
		out := &idm.User{}
		code, _ := resttest.RunRestfulHandler(ctx, h.PutUser, payload, out, nil)
		So(code, ShouldEqual, http.StatusForbidden)
	})

	Convey("A non-admin PUT that keeps the same GroupPath still succeeds", t, func() {
		ctx := ctxFor("alice", "/alice-group", common.PydioProfileStandard)
		payload := &idm.User{
			Uuid:      uBobMove,
			Login:     "bobmove",
			GroupPath: "/bobmove-group",
		}
		out := &idm.User{}
		code, er := resttest.RunRestfulHandler(ctx, h.PutUser, payload, out, nil)
		So(er, ShouldBeNil)
		So(code, ShouldEqual, http.StatusOK)
	})
}

// TestPutUserCreationGroupRestriction covers plan Task 3.3: a non-admin creating a new
// user defaults GroupPath to her own, and is rejected if she asks for a different group.
func TestPutUserCreationGroupRestriction(t *testing.T) {
	h := restpkg.NewUserHandler(context.Background())

	Convey("A non-admin creating a user outside her own group is rejected (403)", t, func() {
		ctx := ctxFor("alice", "/alice-group", common.PydioProfileStandard)
		payload := &idm.User{
			Login:      "newuser-outside",
			GroupPath:  "/some-other-group",
			Attributes: map[string]string{idm.UserAttrHidden: "true"},
		}
		out := &idm.User{}
		code, _ := resttest.RunRestfulHandler(ctx, h.PutUser, payload, out, nil)
		So(code, ShouldEqual, http.StatusForbidden)
	})

	Convey("A non-admin creating a user with no GroupPath defaults to her own group", t, func() {
		ctx := ctxFor("alice", "/alice-group", common.PydioProfileStandard)
		payload := &idm.User{
			Login:      "newuser-default",
			Attributes: map[string]string{idm.UserAttrHidden: "true"},
		}
		out := &idm.User{}
		code, er := resttest.RunRestfulHandler(ctx, h.PutUser, payload, out, nil)
		So(er, ShouldBeNil)
		So(code, ShouldEqual, http.StatusOK)
		So(strings.Trim(out.GroupPath, "/"), ShouldEqual, "alice-group")
	})
}

// TestPutRolesHardening covers plan Task 3.4: checkCanAssignRoles' new signature
// (added-role existence check, teamsOnly gate) plus PutRoles' path-vs-body Login check.
func TestPutRolesHardening(t *testing.T) {
	h := restpkg.NewUserHandler(context.Background())

	Convey("Adding a nonexistent role is rejected, even for an admin caller", t, func() {
		ctx := ctxFor("admin", "/", common.PydioProfileAdmin)
		payload := &idm.User{
			Uuid:  uCarolRoleMissing,
			Roles: []*idm.Role{{Uuid: "does-not-exist"}},
		}
		out := &idm.User{}
		code, _ := resttest.RunRestfulHandler(ctx, h.PutRoles, payload, out, map[string]string{"Login": "carol-role-missing"})
		So(code, ShouldEqual, http.StatusForbidden)
	})

	Convey("A non-WRITE (teams-only) caller touching a non-team role is rejected", t, func() {
		ctx := ctxFor("alice", "/alice-group", common.PydioProfileStandard)
		payload := &idm.User{
			Uuid:  uCarolNonTeam,
			Roles: []*idm.Role{{Uuid: rRoleA}},
		}
		out := &idm.User{}
		code, _ := resttest.RunRestfulHandler(ctx, h.PutRoles, payload, out, map[string]string{"Login": "carol-non-team"})
		So(code, ShouldEqual, http.StatusForbidden)
	})

	Convey("A non-WRITE (teams-only) caller touching a team role succeeds", t, func() {
		ctx := ctxFor("alice", "/alice-group", common.PydioProfileStandard)
		payload := &idm.User{
			Uuid:  uCarolTeamOk,
			Roles: []*idm.Role{{Uuid: rTeamRole}},
		}
		out := &idm.User{}
		code, er := resttest.RunRestfulHandler(ctx, h.PutRoles, payload, out, map[string]string{"Login": "carol-team-ok"})
		So(er, ShouldBeNil)
		So(code, ShouldEqual, http.StatusOK)
	})

	Convey("A path Login mismatching the resolved user's Login is rejected", t, func() {
		ctx := ctxFor("admin", "/", common.PydioProfileAdmin)
		payload := &idm.User{
			Uuid:  uCarolLoginMismatch,
			Roles: nil,
		}
		out := &idm.User{}
		// Path says "alice" but Uuid resolves to carol-login-mismatch: must be rejected
		// before any role-assignment logic even runs.
		code, _ := resttest.RunRestfulHandler(ctx, h.PutRoles, payload, out, map[string]string{"Login": "alice"})
		So(code, ShouldEqual, http.StatusForbidden)
	})
}
