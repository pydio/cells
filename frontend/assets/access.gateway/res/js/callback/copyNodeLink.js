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

import Pydio from 'pydio'
import DOMUtils from 'pydio/util/dom'
const {getNodeLinkSegment} = Pydio.requireLib('boot')

export default function (pydio) {

    return function(){
        const node = pydio.getUserSelection().getUniqueNode();
        const uuid = node && node.getMetadata().get('uuid');
        const segment = getNodeLinkSegment(pydio);
        if(!uuid || !segment){
            return;
        }
        const frontU = pydio.getFrontendUrl();
        const link = `${frontU.protocol}//${frontU.host}/${segment}/${uuid}`;
        DOMUtils.copyToClipboard(link).then(() => {
            pydio.UI.displayMessage('SUCCESS', pydio.MessageHash['action.copy_node_link.copied']);
        }).catch(() => {
            // Show the link so it can still be copied by hand
            pydio.UI.displayMessage('ERROR', pydio.MessageHash['action.copy_node_link.failed'] + ' ' + link);
        });
    }

}
