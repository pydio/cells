/*
 * Copyright 2007-2026 Abstrium SAS <team (at) pyd.io>
 * This file is part of Pydio.
 *
 * Pydio is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * Pydio is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with Pydio.  If not, see <http://www.gnu.org/licenses/>.
 *
 * The latest code can be found at <https://pydio.com>.
 */

import React from 'react'
import browserHistory from 'react-router/lib/browserHistory';
import PydioApi from 'pydio/http/api'

// Values that would shadow existing routes or internal workspaces
const RESERVED_SEGMENTS = ['login', 'logout', 'oauth2', 'homepage', 'settings']

/**
 * URL segment for permanent node links (/{segment}/{uuid}), read from gui.ajax NODE_LINK_SEGMENT.
 * Returns '' when the feature is disabled (empty) or the value is unusable.
 * @param pydio
 * @return {string}
 */
export const getNodeLinkSegment = (pydio) => {
    const value = pydio.getPluginConfigs('gui.ajax').get('NODE_LINK_SEGMENT')
    const segment = (typeof value === 'string' ? value : '').trim().replace(/^\/+|\/+$/g, '')
    // Single URL segment of unreserved characters only (no ?, #, %, / ...)
    if (!/^[A-Za-z0-9._~-]+$/.test(segment) || segment === '.' || segment === '..'
        || segment.indexOf('ws-') === 0 || RESERVED_SEGMENTS.indexOf(segment) > -1) {
        return ''
    }
    return segment
}

/**
 * Resolves /{segment}/:uuid to the first workspace route where the current user can see the node.
 * Server-side GET /n/node/{Uuid} returns Path as "wsSlug/relative/path" (first AppearsIn entry).
 */
const NodeRouterWrapper = (pydio) => {
    class NodeRouter extends React.PureComponent {
        _handle({params, location}) {
            const {uuid} = params
            if (!pydio.user) {
                // MainRouter replays loginOrigin on user_logged
                localStorage.setItem('loginOrigin', location.pathname)
                return
            }
            if (this.resolved === uuid) {
                return
            }
            this.resolved = uuid
            PydioApi.getRestClient().getOrUpdateJwt().then(jwt => {
                const url = pydio.Parameters.get('ENDPOINT_REST_API_V2') + '/n/node/' + encodeURIComponent(uuid) + '?Flags=WithMetaCoreOnly'
                return fetch(url, {headers: {Authorization: 'Bearer ' + jwt}})
            }).then(r => r.ok ? r.json() : {}).then(({Path}) => {
                browserHistory.replace(Path ? '/ws-' + Path.split('/').map(encodeURIComponent).join('/') : '/')
            }).catch(() => browserHistory.replace('/'))
        }

        componentDidMount() {
            this._handle(this.props)
        }

        componentDidUpdate() {
            this._handle(this.props)
        }

        render() {
            return <div>{this.props.children}</div>
        }
    }

    return NodeRouter
}

export default NodeRouterWrapper
