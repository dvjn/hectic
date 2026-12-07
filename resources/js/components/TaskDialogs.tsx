import { router } from '@inertiajs/react';
import { useEffect, useState } from 'react';
import type { Json, Schema, Task, TaskRef, Transition, UserRef } from '@/types';
import { FieldInput, toInput } from './FieldInput';
import { fieldsFor, moveForm, statusLabel, workflowFor } from './schema';
import { Button } from './ui/button';
import { Picker } from './ui/combobox';
import { Modal } from './ui/dialog';
import { Field, TextArea, TextInput } from './ui/field';
import { Select } from './ui/select';

// A task to create. With a label, the type is fixed and the dialog is named
// after it ("New Release"); fields and parent come from where it was started.
export interface NewTaskDraft {
    type: string;
    title: string;
    label?: string;
    fields?: Record<string, Json>;
    parent_id?: number;
}

export function NewTaskDialog({
    open,
    onClose,
    schema,
    members,
    tasks,
    action,
    draft,
}: {
    open: boolean;
    onClose: () => void;
    schema: Schema;
    members: UserRef[];
    tasks: TaskRef[];
    action: string;
    draft?: NewTaskDraft;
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

    const parents = tasks.filter((t) => schema.types.find((x) => x.name === t.type)?.children.includes(type));
    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        router.post(
            action,
            { type, title, description, parent_id: parent ? Number(parent) : null, fields },
            { preserveScroll: true, onError: setErrors, onSuccess: onClose },
        );
    };

    return (
        <Modal open={open} onOpenChange={(o) => !o && onClose()} title={draft?.label ?? 'New Task'}>
            <form onSubmit={submit} className="flex flex-col gap-3">
                <Field label="Title" error={errors.title}>
                    <TextInput data-autofocus value={title} onChange={(e) => setTitle(e.target.value)} />
                </Field>
                {!draft?.label && (
                    <Field label="Type" error={errors.type}>
                        <Select
                            options={schema.types.map((t) => ({ value: t.name, label: t.label }))}
                            value={type}
                            onChange={(v) => v && setType(v)}
                        />
                    </Field>
                )}
                <Field label="Description" error={errors.description}>
                    <TextArea value={description} onChange={(e) => setDescription(e.target.value)} />
                </Field>
                {parents.length > 0 && (
                    <Field label="Parent" error={errors.parent}>
                        <Picker
                            options={parents.map((t) => ({ value: String(t.id), label: `${t.key} ${t.title}` }))}
                            value={parent}
                            onChange={setParent}
                        />
                    </Field>
                )}
                {fieldsFor(schema, type, workflowFor(schema, type)?.initial ?? '')
                    .filter((f) => f.kind !== 'computed')
                    .map((f) => (
                        <Field
                            key={f.name}
                            label={f.label + (f.required ? ' *' : '')}
                            error={errors[`fields.${f.name}`]}
                        >
                            <FieldInput
                                field={f}
                                value={display(fields[f.name], f.kind, members, tasks)}
                                onChange={(v) => setFields({ ...fields, [f.name]: v as Json })}
                                members={members}
                                candidates={tasks}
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

/** Input values (ids) back in display form, so the editors show them. */
function display(v: unknown, kind: string, members: UserRef[], tasks: TaskRef[]): unknown {
    if (kind !== 'user' && kind !== 'task') return v;
    const pool: { id: number }[] = kind === 'user' ? members : tasks;
    if (Array.isArray(v)) return v.map((id) => pool.find((x) => x.id === id)).filter(Boolean);
    return typeof v === 'number' ? pool.find((x) => x.id === v) : null;
}

export interface PendingMove {
    task: Task;
    to: string;
    options: Transition[];
    names: string[];
}

export function MoveDialog({
    move,
    onClose,
    schema,
    members,
    tasks,
    action,
    view,
}: {
    move: PendingMove | null;
    onClose: () => void;
    schema: Schema;
    members: UserRef[];
    tasks: TaskRef[];
    action: (task: Task) => string;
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
                if (move.options.some((t) => moveForm(t, move.task).includes(f.name))) {
                    initial[f.name] = toInput(f, move.task.fields[f.name]) as Json;
                }
            }
            setFields(initial);
        }
    }, [move, schema]);

    const transition = move ? (move.options.find((t) => t.name === via) ?? move.options[0]) : undefined;
    const title = move ? transition?.label || `Move to ${statusLabel(schema, move.task.type, move.to)}` : '';

    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        if (!move) return;
        router.post(
            action(move.task),
            { to: move.to, via: transition?.name ?? '', comment, fields, ...(view ? { view } : {}) },
            { preserveScroll: true, onError: setErrors, onSuccess: onClose },
        );
    };

    return (
        <Modal
            open={move !== null}
            onOpenChange={(o) => !o && onClose()}
            title={move ? `${move.task.key} · ${title}` : ''}
        >
            {move && (
                <form onSubmit={submit} className="flex flex-col gap-3">
                    {move.options.length > 1 && (
                        <Field label="Through">
                            <Select
                                options={move.options.map((t) => ({
                                    value: t.name,
                                    label:
                                        t.label || t.name || `Move to ${statusLabel(schema, move.task.type, move.to)}`,
                                }))}
                                value={via}
                                onChange={(v) => setVia(v ?? '')}
                            />
                        </Field>
                    )}
                    {(transition ? moveForm(transition, move.task) : move.names).map((name) => {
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
                                    value={display(fields[name], f.kind, members, tasks)}
                                    onChange={(v) => setFields({ ...fields, [name]: v as Json })}
                                    members={members}
                                    candidates={tasks}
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
