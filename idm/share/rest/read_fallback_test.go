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

package rest

import (
	"context"
	"testing"

	. "github.com/smartystreets/goconvey/convey"

	"github.com/pydio/cells/v4/common"
	"github.com/pydio/cells/v4/common/auth/claim"
	service2 "github.com/pydio/cells/v4/common/proto/service"
)

// TestCanReadViaWriteFallbackIsSubjectScoped is a pure unit test (no gRPC/backend
// dependency): MatchPolicies builds its ladon warden purely from the policies slice
// passed in, so no real link/workspace needs to exist.
func TestCanReadViaWriteFallbackIsSubjectScoped(t *testing.T) {
	Convey("A READ deny targeting an unrelated subject does not block a WRITE-capable caller's fallback", t, func() {
		id := "link-uuid"
		policies := []*service2.ResourcePolicy{
			{Resource: id, Subject: "profile:admin", Action: service2.ResourcePolicyAction_WRITE, Effect: service2.ResourcePolicy_allow},
			{Resource: id, Subject: "user:bob", Action: service2.ResourcePolicyAction_READ, Effect: service2.ResourcePolicy_deny},
		}
		adminCtx := context.WithValue(context.Background(), claim.ContextKey, claim.Claims{Name: "admin", Profile: common.PydioProfileAdmin})

		h := &SharesHandler{}
		So(h.canReadViaWriteFallback(adminCtx, id, policies), ShouldBeTrue)
	})

	Convey("A READ deny targeting the caller specifically still blocks the fallback", t, func() {
		id := "link-uuid"
		policies := []*service2.ResourcePolicy{
			{Resource: id, Subject: "user:bob", Action: service2.ResourcePolicyAction_WRITE, Effect: service2.ResourcePolicy_allow},
			{Resource: id, Subject: "user:bob", Action: service2.ResourcePolicyAction_READ, Effect: service2.ResourcePolicy_deny},
		}
		bobCtx := context.WithValue(context.Background(), claim.ContextKey, claim.Claims{Name: "bob", Profile: common.PydioProfileStandard})

		h := &SharesHandler{}
		So(h.canReadViaWriteFallback(bobCtx, id, policies), ShouldBeFalse)
	})

	Convey("No WRITE access at all means no fallback, regardless of any READ deny", t, func() {
		id := "link-uuid"
		policies := []*service2.ResourcePolicy{
			{Resource: id, Subject: "user:bob", Action: service2.ResourcePolicyAction_READ, Effect: service2.ResourcePolicy_deny},
		}
		adminCtx := context.WithValue(context.Background(), claim.ContextKey, claim.Claims{Name: "admin", Profile: common.PydioProfileAdmin})

		h := &SharesHandler{}
		So(h.canReadViaWriteFallback(adminCtx, id, policies), ShouldBeFalse)
	})
}
