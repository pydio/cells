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

import "strings"

// DataSourceUuidPrefix is the synthetic uuid prefix used internally to designate the root
// node of a datasource (e.g. "DATASOURCE:personal"). It is never a legitimate value for a
// client-supplied ResourceUuid on a create/put request.
const DataSourceUuidPrefix = "DATASOURCE:"

// reservedNodeUuids lists well-known, non-datasource uuids that a client must never be able
// to claim for a node it creates.
var reservedNodeUuids = map[string]bool{
	"ROOT_GROUP": true,
}

// IsReservedNodeUuid reports whether id is a reserved/well-known uuid (a datasource root alias
// such as "DATASOURCE:personal", or another well-known identifier such as "ROOT_GROUP") that
// must never be accepted as a client-supplied ResourceUuid when creating a node. Honoring such
// an id would let an unprivileged client bind its own node to that reserved identity.
func IsReservedNodeUuid(id string) bool {
	if id == "" {
		return false
	}
	if strings.HasPrefix(id, DataSourceUuidPrefix) {
		return true
	}
	return reservedNodeUuids[id]
}
