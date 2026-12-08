import { usePage } from '@inertiajs/react';
import { useRef } from 'react';
import type { Field, WorkItemRef, UserRef } from '@/types';
import { MultiPicker, Picker } from './ui/combobox';
import { useWorkItemSearch } from './useWorkItemSearch';
import { TextArea, TextInput } from './ui/field';
import { DateField, NumberField } from './ui/inputs';
import { Select } from './ui/select';
import { focusRing } from './ui/styles';

/**
 * Edits one field. Values come in display form (users and work items as objects)
 * and go out in input form (ids), which is what the server takes. A work item
 * field searches the server; `pick` names it there, by default as a field.
 */
export function FieldInput({
    field,
    value,
    onChange,
    members,
    pick = `field:${field.name}`,
    known = [],
}: {
    field: Field;
    value: unknown;
    onChange: (v: unknown) => void;
    members: UserRef[];
    pick?: string;
    known?: WorkItemRef[];
}) {
    const { user } = usePage<{ user?: { handle: string } }>().props;
    const me = members.find((m) => m.handle === user?.handle);
    switch (field.kind) {
        case 'text':
            return field.multiline ? (
                <TextArea value={(value as string) ?? ''} onChange={(e) => onChange(e.target.value || null)} />
            ) : (
                <TextInput value={(value as string) ?? ''} onChange={(e) => onChange(e.target.value || null)} />
            );
        case 'number':
            return (
                <NumberField
                    value={typeof value === 'number' ? value : null}
                    onChange={onChange}
                    min={field.min ?? undefined}
                    max={field.max ?? undefined}
                    integer={field.integer}
                />
            );
        case 'date':
            return <DateField value={(value as string) ?? null} onChange={onChange} />;
        case 'select':
            return (
                <Select
                    clearable
                    options={field.options.map((o) => ({ value: o.name, label: o.label }))}
                    value={(value as string) ?? null}
                    onChange={onChange}
                />
            );
        case 'list':
            return (
                <TextArea
                    placeholder="One per line"
                    value={((value as string[]) ?? []).join('\n')}
                    onChange={(e) => {
                        const items = e.target.value.split('\n');
                        onChange(items.some((x) => x.trim()) ? items : null);
                    }}
                />
            );
        case 'work_item':
            return <WorkItemInput field={field} value={value} onChange={onChange} pick={pick} known={known} />;
        case 'user': {
            const current = value as { id: number } | { id: number }[] | null | undefined;
            const held = Array.isArray(current) ? current.map((x) => x.id) : current ? [current.id] : [];
            const options = members.map((m) => ({ value: String(m.id), label: `${m.name} @${m.handle}` }));
            const toMe =
                me && !held.includes(me.id) ? (
                    <button
                        type="button"
                        onClick={() => onChange(field.multiple ? [...held, me.id] : me.id)}
                        className={`self-start px-1 -mx-1 text-meta text-mute hover:bg-soft hover:text-fg ${focusRing}`}
                    >
                        Assign to me
                    </button>
                ) : null;
            return (
                <div className="flex flex-col gap-1">
                    {field.multiple ? (
                        <MultiPicker
                            options={options}
                            value={held.map(String)}
                            onChange={(next) => onChange(next.length ? next.map(Number) : null)}
                        />
                    ) : (
                        <Picker
                            options={options}
                            value={held.length ? String(held[0]) : null}
                            onChange={(v) => onChange(v === null ? null : Number(v))}
                        />
                    )}
                    {toMe}
                </div>
            );
        }
        case 'computed':
            // Computed fields are read-only; their places show the value instead.
            return null;
    }
}

// Takes its value as refs or as ids; ids show by the refs it has seen, from
// `known`, the value and search results.
function WorkItemInput({
    field,
    value,
    onChange,
    pick,
    known,
}: {
    field: Field;
    value: unknown;
    onChange: (v: unknown) => void;
    pick: string;
    known: WorkItemRef[];
}) {
    const search = useWorkItemSearch(pick);
    const seen = useRef(new Map<number, WorkItemRef>());
    for (const t of [...known, ...search.items]) seen.current.set(t.id, t);
    const raw = (Array.isArray(value) ? value : value === null || value === undefined ? [] : [value]) as (
        | number
        | WorkItemRef
    )[];
    const held = raw.map((x) => {
        if (typeof x !== 'number') {
            seen.current.set(x.id, x);
            return x;
        }
        return seen.current.get(x) ?? { id: x, key: `#${x}`, title: '' };
    });
    const options = refOptions(search.items);
    const selected = refOptions(held);
    if (field.multiple) {
        return (
            <MultiPicker
                search={search}
                options={options}
                selected={selected}
                value={held.map((x) => String(x.id))}
                onChange={(next) => onChange(next.length ? next.map(Number) : null)}
            />
        );
    }
    return (
        <Picker
            search={search}
            options={options}
            selected={selected}
            value={held.length ? String(held[0].id) : null}
            onChange={(v) => onChange(v === null ? null : Number(v))}
        />
    );
}

/** Work items as picker options, once each, grouped by status where known. */
export function refOptions(items: WorkItemRef[]) {
    return items
        .filter((t, i, all) => all.findIndex((x) => x.id === t.id) === i)
        .map((t) => ({ value: String(t.id), label: `${t.key} ${t.title}`, group: t.status }));
}

// The work items a work item's fields point to, as refs.
export function refsIn(item: { fields: Record<string, unknown> }): WorkItemRef[] {
    return Object.values(item.fields).flatMap((v) =>
        (Array.isArray(v) ? v : [v]).filter(
            (x): x is WorkItemRef => typeof x === 'object' && x !== null && 'key' in x && 'title' in x,
        ),
    );
}

/** A field's value as text, for cards, rows and read-only places. */
export function showValue(field: Field | undefined, value: unknown): string {
    if (value === null || value === undefined) return '';
    if (field?.kind === 'select') return field.options.find((o) => o.name === value)?.label ?? showOne(value);
    if (field?.kind === 'date' && typeof value === 'string') {
        return new Date(`${value}T00:00`).toLocaleDateString(undefined, {
            day: 'numeric',
            month: 'short',
            year: 'numeric',
        });
    }
    if (Array.isArray(value)) return value.map((v) => showOne(v)).join(', ');
    return showOne(value);
}

export function showOne(v: unknown): string {
    if (v && typeof v === 'object') {
        const o = v as Partial<UserRef & WorkItemRef>;
        if (o.handle) return o.name ?? o.handle;
        if (o.key) return o.key;
        if (o.name) return o.name;
    }
    if (typeof v === 'number') return Number.isInteger(v) ? String(v) : v.toFixed(2);
    if (typeof v === 'string' || typeof v === 'boolean') return String(v);
    return JSON.stringify(v);
}

/** The input form of a display value: ids for users and work items. */
export function toInput(field: Field, value: unknown): unknown {
    if (field.kind !== 'user' && field.kind !== 'work_item') return value ?? null;
    const id = (x: unknown) => (typeof x === 'number' ? x : (x as { id: number }).id);
    if (Array.isArray(value)) return value.map(id);
    return typeof value === 'number' || (value && typeof value === 'object') ? id(value) : null;
}
