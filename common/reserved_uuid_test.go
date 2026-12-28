/*
 * Copyright (c) 2019-2021. Abstrium SAS <team (at) pydio.com>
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

package common

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"
)

func TestIsReservedNodeUuid(t *testing.T) {

	Convey("A datasource-root alias is reserved", t, func() {
		So(IsReservedNodeUuid("DATASOURCE:personal"), ShouldBeTrue)
		So(IsReservedNodeUuid("DATASOURCE:cellsdata"), ShouldBeTrue)
	})

	Convey("ROOT_GROUP is reserved", t, func() {
		So(IsReservedNodeUuid("ROOT_GROUP"), ShouldBeTrue)
	})

	Convey("An empty id is not reserved", t, func() {
		So(IsReservedNodeUuid(""), ShouldBeFalse)
	})

	Convey("An ordinary generated uuid is not reserved", t, func() {
		So(IsReservedNodeUuid("51b51e5f-8720-4ba0-af71-70ba782f9121"), ShouldBeFalse)
	})
}
