import { router } from '@inertiajs/react';
import { useEffect, useState } from 'react';
import type { Json, Schema, WorkItem, WorkItemRef, Transition, UserRef } from '@/types';
import { FieldInput, refOptions, toInput } from './FieldInput';
import { fieldsFor, moveForm, statusLabel, workflowFor } from './schema';
import { Button } from './ui/button';
import { Picker } from './ui/combobox';
import { Modal } from './ui/dialog';
import { Field, TextArea, TextInput } from './ui/field';
import { Select } from './ui/select';
import { useWorkItemSearch } from './useWorkItemSearch';

// A work item to create: of one of `types` (every type when left out), starting
// with the fields and parent of where it was started.
export interface NewWorkItemDraft {
    type: string;
    title: string;
    types?: string[];
    fields?: Record<string, Json>;
    parent_id?: number;
}

export function NewWorkItemDialog({
    open,
    onClose,
    schema,
    members,
    items,
    action,
    draft,
}: {
    open: boolean;
    onClose: () => void;
    schema: Schema;
    members: UserRef[];
    // Work items the page already has, to show prefilled ids by.
    items: WorkItemRef[];
    action: string;
    draft?: NewWorkItemDraft;
}) {
    const [type, setType] = useState(schema.types[0]?.name ?? '');
    const [title, setTitle] = useState('');
    const [description, setDescription] = useState('');
    const [parent, setParent] = useState<string | null>(null);
    const [fields, setFields] = useState<Record<string, Json>>({});
    const [errors, setErrors] = useState<Record<string, string>>({});

    useEffect(() => {
        if (open) {
            setType(draft?.type ?? schema.types[0]?.name ?? '');
            setTitle(draft?.title ?? '');
            setDescription('');
            setParent(draft?.parent_id ? String(draft.parent_id) : null);
            setFields(draft?.fields ?? {});
            setErrors({});
        }
    }, [open, draft, schema]);

    const types = schema.types.filter((t) => !draft?.types || draft.types.includes(t.name));
    const shown = fieldsFor(schema, type, workflowFor(schema, type)?.initial ?? '').filter(
        (f) => f.kind !== 'computed',
    );
    const hasParent = schema.types.some((t) => t.children.includes(type));
    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        router.post(
            action,
            {
                type,
                title,
                description,
                parent_id: parent ? Number(parent) : null,
                fields: Object.fromEntries(Object.entries(fields).filter(([k]) => shown.some((f) => f.name === k))),
            },
            { preserveScroll: true, onError: setErrors, onSuccess: onClose },
        );
    };

    return (
        <Modal
            open={open}
            onOpenChange={(o) => !o && onClose()}
            title={`New ${types.find((t) => t.name === type)?.label ?? 'Work Item'}`}
        >
            <form onSubmit={submit} className="flex flex-col gap-3">
                <Field label="Title" error={errors.title}>
                    <TextInput data-autofocus value={title} onChange={(e) => setTitle(e.target.value)} />
                </Field>
                {types.length > 1 && (
                    <Field label="Type" error={errors.type}>
                        <Select
                            options={types.map((t) => ({ value: t.name, label: t.label }))}
                            value={type}
                            onChange={(v) => v && setType(v)}
                        />
                    </Field>
                )}
                <Field label="Description" error={errors.description}>
                    <TextArea value={description} onChange={(e) => setDescription(e.target.value)} />
                </Field>
                {hasParent && (
                    <Field label="Parent" error={errors.parent}>
                        <ParentInput type={type} value={parent} onChange={setParent} known={items} />
                    </Field>
                )}
                {shown.map((f) => (
                    <Field key={f.name} label={f.label + (f.required ? ' *' : '')} error={errors[`fields.${f.name}`]}>
                        <FieldInput
                            field={f}
                            value={display(fields[f.name], f.kind, members)}
                            onChange={(v) => setFields({ ...fields, [f.name]: v as Json })}
                            members={members}
                            known={items}
                        />
                    </Field>
                ))}
                {errors.change && <p className="text-danger">{errors.change}</p>}
                <div className="flex justify-end">
                    <Button type="submit" variant="primary" hint="↵">
                        Create
                    </Button>
                </div>
            </form>
        </Modal>
    );
}

/** User ids back in display form, so the editor shows them. Work item inputs take ids. */
function display(v: unknown, kind: string, members: UserRef[]): unknown {
    if (kind !== 'user') return v;
    if (Array.isArray(v)) return v.map((id) => members.find((x) => x.id === id)).filter(Boolean);
    return typeof v === 'number' ? members.find((x) => x.id === v) : null;
}

/** Picks a parent for a work item of `type`, searching the server. */
export function ParentInput({
    type,
    value,
    onChange,
    known = [],
}: {
    type: string;
    value: string | null;
    onChange: (v: string | null) => void;
    known?: WorkItemRef[];
}) {
    const search = useWorkItemSearch(`parent:${type}`);
    const held = [...known, ...search.items].filter((t) => String(t.id) === value);
    return (
        <Picker
            search={search}
            options={refOptions(search.items)}
            selected={refOptions(held.slice(0, 1))}
            value={value}
            onChange={onChange}
        />
    );
}

export interface PendingMove {
    item: WorkItem;
    to: string;
    options: Transition[];
    names: string[];
}

export function MoveDialog({
    move,
    onClose,
    schema,
    members,
    items,
    action,
    view,
}: {
    move: PendingMove | null;
    onClose: () => void;
    schema: Schema;
    members: UserRef[];
    items: WorkItemRef[];
    action: (item: WorkItem) => string;
    view?: string;
}) {
    const [via, setVia] = useState('');
    const [comment, setComment] = useState('');
    const [fields, setFields] = useState<Record<string, Json>>({});
    const [errors, setErrors] = useState<Record<string, string>>({});

    useEffect(() => {
        setVia(move?.options[0]?.name ?? '');
        setComment('');
        setErrors({});
        if (move) {
            const initial: Record<string, Json> = {};
            for (const f of schema.fields) {
                if (move.options.some((t) => moveForm(t, move.item).includes(f.name))) {
                    initial[f.name] = toInput(f, move.item.fields[f.name]) as Json;
                }
            }
            setFields(initial);
        }
    }, [move, schema]);

    const transition = move ? (move.options.find((t) => t.name === via) ?? move.options[0]) : undefined;
    const title = move ? transition?.label || `Move to ${statusLabel(schema, move.item.type, move.to)}` : '';

    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        if (!move) return;
        router.post(
            action(move.item),
            { to: move.to, via: transition?.name ?? '', comment, fields, ...(view ? { view } : {}) },
            { preserveScroll: true, onError: setErrors, onSuccess: onClose },
        );
    };

    return (
        <Modal
            open={move !== null}
            onOpenChange={(o) => !o && onClose()}
            title={move ? `${move.item.key} · ${title}` : ''}
        >
            {move && (
                <form onSubmit={submit} className="flex flex-col gap-3">
                    {move.options.length > 1 && (
                        <Field label="Through">
                            <Select
                                options={move.options.map((t) => ({
                                    value: t.name,
                                    label:
                                        t.label || t.name || `Move to ${statusLabel(schema, move.item.type, move.to)}`,
                                }))}
                                value={via}
                                onChange={(v) => setVia(v ?? '')}
                            />
                        </Field>
                    )}
                    {(transition ? moveForm(transition, move.item) : move.names).map((name) => {
                        if (name === 'comment') {
                            return (
                                <Field key={name} label="Comment" error={errors.comment}>
                                    <TextArea
                                        data-autofocus
                                        value={comment}
                                        onChange={(e) => setComment(e.target.value)}
                                    />
                                </Field>
                            );
                        }
                        const f = schema.fields.find((x) => x.name === name);
                        if (!f) return null;
                        return (
                            <Field key={name} label={f.label} error={errors[`fields.${name}`]}>
                                <FieldInput
                                    field={f}
                                    value={display(fields[name], f.kind, members)}
                                    onChange={(v) => setFields({ ...fields, [name]: v as Json })}
                                    members={members}
                                    known={items}
                                />
                            </Field>
                        );
                    })}
                    {(errors.status ?? errors.change) && (
                        <p className="text-danger">{errors.status ?? errors.change}</p>
                    )}
                    <div className="flex justify-end">
                        <Button type="submit" variant="primary" hint="↵">
                            {title}
                        </Button>
                    </div>
                </form>
            )}
        </Modal>
    );
}
