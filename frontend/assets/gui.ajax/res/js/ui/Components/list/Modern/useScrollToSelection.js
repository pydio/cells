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

import {useEffect} from 'react'

/**
 * Scrolls the selected entry into view when exactly one node is selected
 * (multi-selection, e.g. select-all, must not make the list jump).
 * Works for non-virtualized layouts where entries are direct children of containerRef
 * and carry the 'selected' class (see ModernListEntry).
 */
export const useScrollToSelection = (containerRef, selection, items) => {
    useEffect(() => {
        if (!containerRef.current || !selection || selection.size !== 1) {
            return
        }
        const el = containerRef.current.querySelector(':scope > .selected')
        if (el) {
            el.scrollIntoView({block: 'nearest'})
        }
    }, [selection, items]) // items: selected row may be rendered after the selection is set
}
