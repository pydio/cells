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

package share

import (
	"testing"

	"github.com/pydio/cells/v5/common/permissions"
	"github.com/pydio/cells/v5/common/utils/kv"

	. "github.com/smartystreets/goconvey/convey"
)

func TestIsActionAllowedFromScopes(t *testing.T) {

	Convey("No ACL at all for this action: allowed by default", t, func() {
		values := kv.NewStore().Val()
		So(isActionAllowedFromScopes(values, []string{permissions.FrontWsScopeAll}), ShouldBeTrue)
	})

	Convey("Scope ALL denies, no SHARED override: denied", t, func() {
		store := kv.NewStore()
		_ = store.Val(permissions.FrontWsScopeAll).Set(false)
		So(isActionAllowedFromScopes(store.Val(), []string{permissions.FrontWsScopeAll}), ShouldBeFalse)
	})

	Convey("Scope ALL denies, SHARED explicitly re-allows: last scope wins", t, func() {
		store := kv.NewStore()
		_ = store.Val(permissions.FrontWsScopeAll).Set(false)
		_ = store.Val(permissions.FrontWsScopeShared).Set(true)
		So(isActionAllowedFromScopes(store.Val(), []string{permissions.FrontWsScopeAll, permissions.FrontWsScopeShared}), ShouldBeTrue)
	})

	Convey("Scope ALL allows (default), SHARED denies: last scope wins", t, func() {
		store := kv.NewStore()
		_ = store.Val(permissions.FrontWsScopeShared).Set(false)
		So(isActionAllowedFromScopes(store.Val(), []string{permissions.FrontWsScopeAll, permissions.FrontWsScopeShared}), ShouldBeFalse)
	})
}
