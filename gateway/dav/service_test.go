/*
 * Copyright (c) 2018. Abstrium SAS <team (at) pydio.com>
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

package dav

import (
	"testing"

	"github.com/pydio/cells/v5/common/nodes"
	"github.com/pydio/cells/v5/common/nodes/events"

	. "github.com/smartystreets/goconvey/convey"
)

func TestDAVRouterReadEvents(t *testing.T) {
	Convey("DAV enables share-link read enforcement while retaining existing router options", t, func() {
		options := nodes.RouterOptions{}
		for _, option := range davRouterOptions() {
			option(&options)
		}
		So(options.AuditEvent, ShouldBeTrue)
		So(options.SynchronousCache, ShouldBeTrue)
		So(options.SynchronousTasks, ShouldBeTrue)
		So(options.LogReadEvents, ShouldBeTrue)
		events.WithRead()(&options)
		So(len(options.Wrappers), ShouldEqual, 1)
		if len(options.Wrappers) == 1 {
			_, ok := options.Wrappers[0].(*events.HandlerRead)
			So(ok, ShouldBeTrue)
		}
	})
}
