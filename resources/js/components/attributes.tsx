import { showValue } from '@/components/FieldInput';
import { Named } from '@/components/Icon';
import { statusIcon, statusLabel, typeLabel } from '@/components/schema';

import type { Schema, WorkItem } from '@/types';

/** What a work item holds of an attribute or field, as text: '' when it's empty. */
export function attribute(schema: Schema, item: WorkItem, name: string): string {
    switch (name) {
        case 'key':
            return item.key;
        case 'title':
            return item.title;
        case 'type':
            return typeLabel(schema, item.type);
        case 'status':
            return statusLabel(schema, item.type, item.status);
        case 'tags':
            return item.tags.map((t) => `#${t}`).join(' ');
        case 'parent':
            return item.parent?.key ?? '';
        case 'description':
            return item.description ?? '';
        case 'created_at':
        case 'updated_at':
        case 'status_changed_at': {
            const at = {
                created_at: item.createdAt,
                updated_at: item.updatedAt,
                status_changed_at: item.statusChangedAt,
            }[name];
            return new Date(at).toLocaleDateString();
        }
    }
    const f = schema.fields.find((x) => x.name === name);
    return showValue(f, item.fields[name]);
}

/** The icon of the value a work item holds: a status's, or a select option's. */
export function valueIcon(schema: Schema, item: WorkItem, name: string): string | undefined {
    if (name === 'status') return statusIcon(schema, item.type, item.status);
    const field = schema.fields.find((f) => f.name === name);
    return field?.options.find((o) => o.name === item.fields[name])?.icon;
}

/** An attribute as text, or as `text`, with its value's icon when it's a status or an option that has one. */
export function Shown({
    schema,
    item,
    name,
    text = attribute(schema, item, name),
}: {
    schema: Schema;
    item: WorkItem;
    name: string;
    text?: string;
}) {
    return <Named icon={valueIcon(schema, item, name)}>{text}</Named>;
}

/** The name of an attribute or field. */
export function labelOf(schema: Schema, name: string): string {
    const f = schema.fields.find((x) => x.name === name);
    if (f) return f.label;
    return name.replace(/_/g, ' ').replace(/^./, (c) => c.toUpperCase());
}
