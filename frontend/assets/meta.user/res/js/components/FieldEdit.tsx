/*
 * Copyright 2007-2021 Charles du Jeu - Abstrium SAS <team (at) pyd.io>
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

import React, { useCallback } from 'react';
import { getCssLabels } from '../fields/CssLabelsField';
import { TextInput } from '../fieldsv2/TextInput';
import { Selector } from '../fieldsv2/Select';
import { RatingInput } from '../fieldsv2/RatingInput';
import { SwitchInput } from '../fieldsv2/SwitchInput';
import { NumbersInput } from '../fieldsv2/NumbersInput';
import { DateTimeInput } from '../fieldsv2/DateTimeInput';
import { DateInput } from '../fieldsv2/DateInput';
import { TimeInput } from '../fieldsv2/TimeInput';
import { URLInput } from '../fieldsv2/URLInput';
import { TagsCloudInput } from '../fieldsv2/TagsCloudInput';
import { AutoCompleteInput } from '../fieldsv2/AutoCompleteInput';
import { InputProps, Items } from '../fieldsv2/CommonInputProps';
import MetaClient from '../MetaClient';
import { NamespaceMeta } from './MetaSpec';
import { useEntityEditableValues } from '../hooks/useEntityEditableValues';
import { getNumberPrefix, getNumberSuffix } from '../formatters/numbers';
import './FieldEdit.css';

interface FieldEditProps {
    context: any;
    name: string;
    meta: NamespaceMeta;
    value: any;
    isToggable?: boolean;
    isEditing?: boolean;
    onFocus?: (e: any) => void;
    onBlur?: (e: any) => void;
    shouldHideLabel?: boolean;
}

type FieldEditInternalProps = Omit<FieldEditProps, 'isEditing' | 'isToggable'>;

const noop = () => {};

/**
 * Renders a single metadata field in edit mode
 */
const FieldEditInternal: React.FC<FieldEditInternalProps> = ({
    context,
    name,
    meta,
    onFocus = noop,
    onBlur = noop,
    shouldHideLabel,
}) => {
    const { state, actions } = context;
    const { type, readonly, required, label, data } = meta;
    // A pre-computed editableValues (e.g. evaluated by the uploader from the
    // session's entities) takes precedence; otherwise resolve it via the hook.
    const { editableValues: fetchedEditableValues } = useEntityEditableValues(
        type === 'tag_cloud' && meta.editableValues === undefined
            ? meta.entityUUID
            : undefined,
    );
    const editableValues = meta.editableValues ?? fetchedEditableValues;
    
    const localDataLoader = useCallback(() => {
        return MetaClient.getInstance()
            .listTags(name)
            .then((tags) => {
                return tags.filter((t) => t);
            });
    }, [name]);

    const formatType = data?.format as NumberFormat;

    const value = state.formState.get(name);
    const errorText = state.errors?.[name];

    const onCommitChange = useCallback(
        (v) => {
            actions.setFormState(state.formState.set(name, v));

            // NOTE: Only save on change if there are no errors
            actions.setShouldSave(Object.keys(state.errors).length === 0);
        },
        [state.formState, state.errors, actions],
    );

    const onChange = useCallback(
        (v) => {
            actions.setFormState(state.formState.set(name, v));
        },
        [state.formState, actions],
    );

    let baseProps: InputProps = {
        name,
        label: shouldHideLabel ? null : label,
        required,
        description: meta.description,
        disabled: readonly,
        value,
        onCommitChange,
        onChange,
        onFocus,
        onBlur,
        errorText,
    };

    switch (type) {
        case 'stars_rate':
            return <RatingInput {...baseProps} />;
        case 'choice':
            const {
                data: { items = [], steps = false },
            } = meta;
            return <Selector {...baseProps} items={items} stepper={steps} />;
        case 'css_label':
            const cssLabels = getCssLabels();
            const cssItems: Items[] = Object.keys(cssLabels).map((id) => {
                return {
                    ...cssLabels[id],
                    key: id,
                    value: cssLabels[id].label,
                };
            });
            return <Selector {...baseProps} items={cssItems} />;
        case 'auto_complete':
            return (
                <AutoCompleteInput
                    {...baseProps}
                    value={state.formState.get(name) || ''}
                    onCommitChange={(v) => onCommitChange([v])}
                    data={[]}
                    dataLoader={localDataLoader}
                />
            );
        case 'tag_cloud':
            return (
                <TagsCloudInput
                    {...baseProps}
                    value={state.formState.get(name) || ''}
                    data={[]}
                    dataLoader={localDataLoader}
                    {...(meta.entityUUID && { editableValues })}
                />
            );
        case 'tags':
            return (
                <TagsCloudInput
                    {...baseProps}
                    value={state.formState.get(name) || ''}
                    data={[]}
                    dataLoader={localDataLoader}
                />
            );
        case 'date':
            if (formatType === 'time') {
                return <TimeInput {...baseProps} />;
            }
            if (formatType === 'date') {
                return <DateInput {...baseProps} />;
            }
            return <DateTimeInput {...baseProps} />;
        case 'integer':
            return (
                <NumbersInput
                    {...baseProps}
                    prefix={getNumberPrefix(formatType)}
                    suffix={getNumberSuffix(formatType)}
                />
            );
        case 'boolean':
            return <SwitchInput {...baseProps} />;
        case 'url':
            // NOTE: value must default to '' (never undefined/null) here.
            // Mantine's underlying <input> is only "controlled" while it
            // keeps receiving a string value; once a previously-set field's
            // value prop becomes undefined (switching to a node/record with
            // no value for this field), React stops syncing the DOM input
            // and the browser keeps showing the last real value it painted
            // ("ghosting" a previous record's value). See the same fix
            // already applied below for auto_complete/tag_cloud/tags.
            return <URLInput {...baseProps} value={value || ''} />;
        default:
            // NOTE: see the 'url' case above for why the explicit `|| ''`
            // fallback is required instead of passing the raw (possibly
            // undefined) `value` through via {...baseProps}.
            return (
                <TextInput {...baseProps} subType={type} value={value || ''} />
            );
    }
};

export const FieldEdit = ({
    isEditing,
    isToggable,
    ...props
}: FieldEditProps) => {
    // NOTE: fixes the issue with Field label/input split in
    // the Prompt To Upload dialog
    return (
        <div
            className={`editField ${isToggable ? 'toggable' : ''} ${isEditing ? '' : 'disabled'}`}
        >
            <FieldEditInternal {...props} />
        </div>
    );
};
