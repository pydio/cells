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

// Package dav provides a REST gateway to communicate with pydio backend via the webdav protocol.
package dav

import (
	"context"
	"net/http"

	"github.com/pydio/cells/v5/common"
	"github.com/pydio/cells/v5/common/config/routing"
	"github.com/pydio/cells/v5/common/nodes"
	"github.com/pydio/cells/v5/common/nodes/compose"
	"github.com/pydio/cells/v5/common/nodes/path"
	"github.com/pydio/cells/v5/common/runtime"
	"github.com/pydio/cells/v5/common/service"
)

var (
	davRouter nodes.Handler
)

func davRouterOptions() []nodes.Option {
	return []nodes.Option{
		nodes.WithReadEventsLogging(),
		nodes.WithAuditEventsLogging(),
		nodes.WithSynchronousCaching(),
		nodes.WithSynchronousTasks(),
	}
}

func RouterWithOptionalPrefix(runtime context.Context, s ...string) nodes.Handler {
	if davRouter == nil {
		davRouter = compose.PathClient(davRouterOptions()...)
	}
	if len(s) == 0 {
		return davRouter
	}
	pf := path.NewPermanentPrefix(s[0])
	return pf.Adapt(davRouter, nodes.RouterOptions{})
}

// GetHandler is public to let external package spinning a DAV http handler
func GetHandler(ctx context.Context, davPrefix, routerPrefix string) (http.Handler, nodes.Handler) {
	ro := RouterWithOptionalPrefix(ctx, routerPrefix)
	handler := newHandler(ctx, davPrefix, ro)
	return handler, ro
}

func init() {

	routing.RegisterRoute(common.RouteDAV, "WebDAV API", common.DefaultRouteDAV)

	runtime.Register("main", func(ctx context.Context) {
		service.NewService(
			service.Name(common.ServiceGatewayDav),
			service.Context(ctx),
			service.Tag(common.ServiceTagGateway),
			service.Description("DAV Gateway to tree service"),
			service.WithHTTP(func(runtimeCtx context.Context, mux routing.RouteRegistrar) error {
				// TODO CHECK PREFIX MANAGEMENT
				handler := newHandler(runtimeCtx, "", RouterWithOptionalPrefix(ctx), "Cells DAV")
				mux.Route(common.RouteDAV).Handle("/", handler, routing.WithStripPrefix())
				return nil
			}),
			service.WithHTTPStop(func(ctx context.Context, mux routing.RouteRegistrar) error {
				mux.DeregisterRoute(common.RouteDAV)
				return nil
			}),
		)
	})
}
