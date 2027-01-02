import { useForm } from '@inertiajs/react';
import { useEffect, useState } from 'react';
import type { Command, Json, Schema, WorkItem, WorkItemRef, Transition, UserRef } from '@/types';
import { FieldInput, peopleIn, refOptions, refsIn, toInput } from './FieldInput';
import { Named } from './Icon';
import { fieldIcon, fieldsFor, moveForm, statusIcon, statusLabel, typeIcon, workflowFor } from './schema';
import { Button } from './ui/button';
import { MultiPicker, Picker } from './ui/combobox';
import { Modal } from './ui/dialog';
import { Field, TextArea, TextInput } from './ui/field';
import { Select } from './ui/select';
import { toast } from './ui/toast';
import { useWorkItemSearch } from './useWorkItemSearch';

// A work item to create: of one of `types` (every type when left out), starting
// with the fields, parent and tags of where it was started.
export interface NewWorkItemDraft {
    type: string;
    title: string;
    types?: string[];
    fields?: Record<string, Json>;
    parent_id?: number;
    tags?: string[];
}

export function NewWorkItemDialog({
    open,
    onClose,
    schema,
    people,
    items,
    action,
    draft,
}: {
    open: boolean;
    onClose: () => void;
    schema: Schema;
    // People and work items the page already has, to show prefilled ids by.
    people: UserRef[];
    items: WorkItemRef[];
    action: string;
    draft?: NewWorkItemDraft;
}) {
    const form = useForm({
        type: schema.types[0]?.name ?? '',
        title: '',
        description: '',
        parent_id: null as number | null,
        tags: [] as string[],
    });
    // Field values stay out of the form's data: its types can't take Json.
    const [fields, setFields] = useState<Record<string, Json>>({});
    const errors = form.errors as Record<string, string>;
    const { type } = form.data;

    useEffect(() => {
        if (open) {
            form.setData({
                type: draft?.type ?? schema.types[0]?.name ?? '',
                title: draft?.title ?? '',
                description: '',
                parent_id: draft?.parent_id ?? null,
                tags: draft?.tags ?? [],
            });
            setFields(draft?.fields ?? {});
            form.clearErrors();
        }
    }, [open, draft, schema]);

    const types = schema.types.filter((t) => !draft?.types || draft.types.includes(t.name));
    const shown = fieldsFor(schema, type, workflowFor(schema, type)?.initial ?? '').filter(
        (f) => f.kind !== 'computed',
    );
    const hasParent = schema.types.some((t) => t.children.includes(type));
    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        if (form.processing) return;
        form.transform((d) => ({
            ...d,
            fields: Object.fromEntries(Object.entries(fields).filter(([k]) => shown.some((f) => f.name === k))),
        }));
        form.post(action, { preserveScroll: true, onSuccess: onClose });
    };

    return (
        <Modal
            open={open}
            onOpenChange={(o) => !o && onClose()}
            title={
                <Named icon={typeIcon(schema, type)}>
                    New {types.find((t) => t.name === type)?.label ?? 'Work Item'}
                </Named>
            }
        >
            <form onSubmit={submit} className="flex flex-col gap-3">
                <Field label="Title" error={errors.title}>
                    <TextInput
                        data-autofocus
                        value={form.data.title}
                        onChange={(e) => form.setData('title', e.target.value)}
                    />
                </Field>
                {types.length > 1 && (
                    <Field label="Type" icon={fieldIcon(schema, 'type')} error={errors.type}>
                        <Select
                            options={types.map((t) => ({ value: t.name, label: t.label, icon: t.icon }))}
                            value={type}
                            onChange={(v) => v && form.setData('type', v)}
                        />
                    </Field>
                )}
                <Field label="Description" error={errors.description}>
                    <TextArea
                        value={form.data.description}
                        onChange={(e) => form.setData('description', e.target.value)}
                    />
                </Field>
                {hasParent && (
                    <Field label="Parent" icon={fieldIcon(schema, 'parent')} error={errors.parent}>
                        <ParentInput
                            type={type}
                            value={form.data.parent_id === null ? null : String(form.data.parent_id)}
                            onChange={(v) => form.setData('parent_id', v === null ? null : Number(v))}
                            known={items}
                        />
                    </Field>
                )}
                {shown.map((f) => (
                    <Field
                        key={f.name}
                        label={f.label + (f.required ? ' *' : '')}
                        icon={fieldIcon(schema, f.name)}
                        error={errors[`fields.${f.name}`]}
                    >
                        <FieldInput
                            field={f}
                            value={fields[f.name]}
                            onChange={(v) => setFields({ ...fields, [f.name]: v as Json })}
                            people={people}
                            known={items}
                        />
                    </Field>
                ))}
                {draft?.tags && (
                    <Field label="Tags" error={errors.tags}>
                        <TagsInput value={form.data.tags} onChange={(v) => form.setData('tags', v)} />
                    </Field>
                )}
                {errors.change && <p className="text-danger">{errors.change}</p>}
                <div className="flex justify-end">
                    <Button type="submit" variant="primary" disabled={form.processing}>
                        Create
                    </Button>
                </div>
            </form>
        </Modal>
    );
}

function TagsInput({
    value,
    onChange,
    known = [],
}: {
    value: string[];
    onChange: (v: string[]) => void;
    /** Tags to offer. */
    known?: string[];
}) {
    return (
        <MultiPicker
            create
            placeholder="Add a tag…"
            options={[...new Set([...known, ...value])].map((t) => ({ value: t, label: t }))}
            value={value}
            onChange={onChange}
        />
    );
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
    // Where the work item goes in the view's order, when it was dropped there.
    place?: { after: number } | { before: number } | null;
    // Fields the drop sets, like a board lane's assignee.
    fields?: Record<string, Json>;
    // The tags and parent the drop sets, as the request sends them.
    attributes?: Record<string, Json>;
}

export function MoveDialog({
    move,
    onClose,
    schema,
    people = [],
    items,
    tags,
    action,
    view,
}: {
    move: PendingMove | null;
    onClose: () => void;
    schema: Schema;
    people?: UserRef[];
    items: WorkItemRef[];
    /** Tags to offer. */
    tags: string[];
    action: (item: WorkItem) => string;
    view?: string;
}) {
    const form = useForm({ to: '', via: '', comment: '', description: '', tags: [] as string[], view: view ?? '' });
    const [fields, setFields] = useState<Record<string, Json>>({});
    const errors = form.errors as Record<string, string>;
    const { via, comment } = form.data;

    useEffect(() => {
        form.clearErrors();
        if (!move) return;
        const initial: Record<string, Json> = {};
        for (const f of schema.fields) {
            if (move.options.some((t) => moveForm(t, move.item).includes(f.name))) {
                initial[f.name] = toInput(
                    f,
                    move.fields && f.name in move.fields ? move.fields[f.name] : move.item.fields[f.name],
                ) as Json;
            }
        }
        form.setData({
            to: move.to,
            via: move.options[0]?.name ?? '',
            comment: '',
            description: move.item.description ?? '',
            tags: (move.attributes?.tags as string[] | undefined) ?? move.item.tags,
            view: view ?? '',
        });
        setFields(initial);
    }, [move, schema]);

    const transition = move ? (move.options.find((t) => t.name === via) ?? move.options[0]) : undefined;
    const names = move ? (transition ? moveForm(transition, move.item) : move.names) : [];
    const title = move ? transition?.label || `Move to ${statusLabel(schema, move.item.type, move.to)}` : '';
    const iconOf = (t?: Transition) => (t?.label ? t.icon : move ? statusIcon(schema, move.item.type, move.to) : '');
    const known = move ? [...items, ...refsIn(move.item)] : items;

    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        if (!move || form.processing) return;
        form.transform(({ description, tags, ...d }) => ({
            ...d,
            via: transition?.name ?? '',
            fields: { ...move.fields, ...fields },
            ...move.attributes,
            ...(names.includes('description') && { description }),
            ...(names.includes('tags') && { tags }),
            ...move.place,
        }));
        form.post(action(move.item), { preserveScroll: true, onSuccess: onClose });
    };

    return (
        <Modal
            open={move !== null}
            onOpenChange={(o) => !o && onClose()}
            title={
                move && (
                    <>
                        {move.item.key} · <Named icon={iconOf(transition)}>{title}</Named>
                    </>
                )
            }
        >
            {move && (
                <form onSubmit={submit} className="flex flex-col gap-3">
                    {move.options.length > 1 && (
                        <Field label="Through">
                            <Select
                                options={move.options.map((t) => ({
                                    value: t.name,
                                    icon: iconOf(t),
                                    label:
                                        t.label || t.name || `Move to ${statusLabel(schema, move.item.type, move.to)}`,
                                }))}
                                value={via}
                                onChange={(v) => form.setData('via', v ?? '')}
                            />
                        </Field>
                    )}
                    {names.map((name) => {
                        if (name === 'comment') {
                            return (
                                <Field key={name} label="Comment" error={errors.comment}>
                                    <TextArea
                                        data-autofocus
                                        value={comment}
                                        onChange={(e) => form.setData('comment', e.target.value)}
                                    />
                                </Field>
                            );
                        }
                        if (name === 'description') {
                            return (
                                <Field key={name} label="Description" error={errors.description}>
                                    <TextArea
                                        value={form.data.description}
                                        onChange={(e) => form.setData('description', e.target.value)}
                                    />
                                </Field>
                            );
                        }
                        if (name === 'tags') {
                            return (
                                <Field key={name} label="Tags" error={errors.tags}>
                                    <TagsInput
                                        value={form.data.tags}
                                        onChange={(v) => form.setData('tags', v)}
                                        known={tags}
                                    />
                                </Field>
                            );
                        }
                        const f = schema.fields.find((x) => x.name === name);
                        if (!f) return null;
                        return (
                            <Field
                                key={name}
                                label={f.label}
                                icon={fieldIcon(schema, f.name)}
                                error={errors[`fields.${name}`]}
                            >
                                <FieldInput
                                    field={f}
                                    value={fields[name]}
                                    onChange={(v) => setFields({ ...fields, [name]: v as Json })}
                                    people={[...people, ...peopleIn(move.item)]}
                                    known={known}
                                />
                            </Field>
                        );
                    })}
                    {(errors.status ?? errors.parent ?? errors.change) && (
                        <p className="text-danger">{errors.status ?? errors.parent ?? errors.change}</p>
                    )}
                    <div className="flex justify-end">
                        <Button type="submit" variant="primary" disabled={form.processing}>
                            {title}
                        </Button>
                    </div>
                </form>
            )}
        </Modal>
    );
}

// Asks for a command's input, then runs it.
export function CommandDialog({
    command,
    onClose,
    action,
}: {
    command: Command | null;
    onClose: () => void;
    action: string;
}) {
    const form = useForm({ name: '' });
    const errors = form.errors as Record<string, string>;
    // The input stays out of the form's data: its types can't take Json.
    const [value, setValue] = useState<unknown>(null);
    const [seen, setSeen] = useState<Command | null>(null);
    if (command !== seen) {
        setSeen(command);
        setValue(null);
        form.clearErrors();
    }
    const input = command?.input;
    return (
        <Modal
            open={command !== null}
            onOpenChange={(o) => !o && onClose()}
            title={<Named icon={command?.icon}>{command?.name}</Named>}
        >
            {command && input && (
                <form
                    className="flex flex-col gap-3"
                    onSubmit={(e) => {
                        e.preventDefault();
                        if (form.processing) return;
                        form.transform(() => ({ name: command.name, input: toInput(input, value) as Json }));
                        form.post(action, {
                            preserveScroll: true,
                            onSuccess: () => {
                                onClose();
                                toast.success(`Ran ${command.name}`);
                            },
                        });
                    }}
                >
                    {command.description && <p className="text-mute">{command.description}</p>}
                    <Field label={input.label} icon={input.icon} error={errors.input}>
                        <FieldInput field={input} value={value} onChange={setValue} pick={`input:${command.name}`} />
                    </Field>
                    {errors.change && <p className="text-danger">{errors.change}</p>}
                    <div className="flex justify-end">
                        <Button type="submit" variant="primary" disabled={form.processing}>
                            Run
                        </Button>
                    </div>
                </form>
            )}
        </Modal>
    );
}
