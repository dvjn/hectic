import { usePage } from '@inertiajs/react';
import type { Field, WorkItemRef, UserRef } from '@/types';
import { MultiPicker, Picker } from './ui/combobox';
import { TextArea, TextInput } from './ui/field';
import { DateField, NumberField } from './ui/inputs';
import { Select } from './ui/select';
import { focusRing } from './ui/styles';

/**
 * Edits one field. Values come in display form (users and work items as objects)
 * and go out in input form (ids), which is what the server takes.
 */
export function FieldInput({
    field,
    value,
    onChange,
    members,
    candidates = [],
}: {
    field: Field;
    value: unknown;
    onChange: (v: unknown) => void;
    members: UserRef[];
    candidates?: WorkItemRef[];
}) {
    const { choices, user } = usePage<{ choices?: Record<string, number[]>; user?: { handle: string } }>().props;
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
        case 'user':
        case 'work_item': {
            const current = value as { id: number } | { id: number }[] | null | undefined;
            const held = Array.isArray(current) ? current.map((x) => x.id) : current ? [current.id] : [];
            const allowed = field.kind === 'work_item' ? choices?.[field.name] : undefined;
            const options =
                field.kind === 'user'
                    ? members.map((m) => ({ value: String(m.id), label: `${m.name} @${m.handle}` }))
                    : candidates
                          .filter((t) => !field.to || (t.type && field.to.includes(t.type)))
                          .filter((t) => !allowed || allowed.includes(t.id) || held.includes(t.id))
                          .filter((t, i, all) => all.findIndex((x) => x.id === t.id) === i)
                          .map((t) => ({ value: String(t.id), label: `${t.key} ${t.title}`, group: t.status }));
            const toMe =
                field.kind === 'user' && me && !held.includes(me.id) ? (
                    <button
                        type="button"
                        onClick={() => onChange(field.multiple ? [...held, me.id] : me.id)}
                        className={`self-start px-1 -mx-1 text-meta text-mute hover:bg-soft hover:text-fg ${focusRing}`}
                    >
                        Assign to me
                    </button>
                ) : null;
            if (field.multiple) {
                const ids = Array.isArray(current) ? current.map((x) => String(x.id)) : [];
                return (
                    <div className="flex flex-col gap-1">
                        <MultiPicker
                            options={options}
                            value={ids}
                            onChange={(next) => onChange(next.length ? next.map(Number) : null)}
                        />
                        {toMe}
                    </div>
                );
            }
            const id = current && !Array.isArray(current) ? String(current.id) : null;
            return (
                <div className="flex flex-col gap-1">
                    <Picker options={options} value={id} onChange={(v) => onChange(v === null ? null : Number(v))} />
                    {toMe}
                </div>
            );
        }
        default:
            return <p className="text-mute">Not editable yet</p>;
    }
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
    if (Array.isArray(value)) return value.map((x: { id: number }) => x.id);
    return value && typeof value === 'object' ? (value as { id: number }).id : null;
}
