import { ArrowUpRight, Check, ChevronRight, Clock, Copy, Link2, Play, Trash2, Zap } from 'lucide-react';
import { diffWordsWithSpace } from 'diff';
import { Link, router } from '@inertiajs/react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { AppShell } from '@/layouts/AppShell';
import { FieldInput, showOne, showValue, toInput } from '@/components/FieldInput';
import {
    actionsFrom,
    fieldsFor,
    moveForm,
    statusLabel,
    transitionsTo,
    typeLabel,
    workflowFor,
} from '@/components/schema';
import { useKeys } from '@/components/keys';
import { lastView } from '@/components/lastView';
import { MoveDialog, type PendingMove } from '@/components/WorkItemDialogs';
import { Button } from '@/components/ui/button';
import { MultiPicker, Picker } from '@/components/ui/combobox';
import { ConfirmDialog, Modal } from '@/components/ui/dialog';
import { Field as Row } from '@/components/ui/field';
import { focusRing } from '@/components/ui/styles';
import { LongText } from '@/components/LongText';
import { toast } from '@/components/ui/toast';
import type { Command, Field, Json, Schema, Shell, WorkItem, WorkItemRef, UserRef } from '@/types';

interface Change {
    id: number;
    kind: string;
    from: string | null;
    to: string | null;
    transition: string | null;
    diff: Record<string, { old: unknown; new: unknown }>;
    comment: string | null;
    actor?: string;
    createdAt: string;
    source: { kind: string; view?: string; name?: string };
    failures?: { line: number; message: string }[];
}

interface Props extends Shell {
    schema: Schema;
    item: WorkItem;
    computed: Record<string, { value: unknown; error?: string }>;
    history: Change[];
    candidates: WorkItemRef[];
    members: UserRef[];
    tags: string[];
}

export default function Show({ schema, item, computed, history, candidates: others, members, tags, ...shell }: Props) {
    const candidates = [...shell.targets, ...others].filter(
        (t, i, all) => t.id !== item.id && all.findIndex((x) => x.id === t.id) === i,
    );
    const base = `/w/${shell.workspace.slug}/${schema.key}`;
    const url = `${base}/items/${item.key}`;
    const [errors, setErrors] = useState<Record<string, string>>({});
    const [running, setRunning] = useState<Command | null>(null);
    const commands = schema.commands.filter((c) => !c.types || c.types.includes(item.type));
    const run = (name: string, input: Json, onError?: (e: Record<string, string>) => void) =>
        router.post(
            `${url}/commands`,
            { name, input },
            {
                preserveScroll: true,
                onSuccess: () => {
                    setRunning(null);
                    toast.success(`Ran ${name}`);
                },
                onError:
                    onError ??
                    ((e) => toast.error(`Couldn't run ${name}`, { description: Object.values(e).join(' ') })),
            },
        );
    const [pending, setPending] = useState<PendingMove | null>(null);
    const wf = workflowFor(schema, item.type);

    const save = (data: Record<string, Json>, done?: () => void, failed?: (e: Record<string, string>) => void) =>
        router.patch(url, data, {
            preserveScroll: true,
            onError: (e) => {
                // A refusal of the whole change has no field to show it on.
                const { change, ...fields } = e;
                if (change) toast.error("Couldn't save", { description: change });
                setErrors(fields);
                failed?.(e);
            },
            onSuccess: () => {
                setErrors({});
                done?.();
            },
        });

    const move = (to: string, via?: string) => {
        if (!wf) return;
        const options = transitionsTo(wf, item.status, to).filter((t) => !via || t.name === via);
        if (options.length === 0) return;
        const names = moveForm(options[0], item);
        if (names.length > 0) {
            setPending({ item, to, options, names });
            return;
        }
        router.post(
            `${url}/moves`,
            { to, via: options[0].name },
            {
                preserveScroll: true,
                onError: (e) =>
                    toast.error(`Couldn't move to ${statusLabel(schema, item.type, to)}`, {
                        description: Object.values(e).join(' '),
                    }),
            },
        );
    };

    const remembered = lastView(base);
    const from = shell.views.find((v) => v.name === remembered) ?? shell.views[0];
    const back = from ? `${base}/views/${from.name}` : base;
    const keys = useMemo(() => ({ Escape: () => router.visit(back) }), [back]);
    useKeys(keys);
    const [deleting, setDeleting] = useState(false);
    const copy = (text: string, what: string) =>
        navigator.clipboard.writeText(text).then(
            () => toast.success(`${what} copied`),
            () => toast.error(`Couldn't copy the ${what.toLowerCase()}`),
        );

    const parentUrl = item.parent ? `${base}/items/${item.parent.key}` : '';
    const parents = candidates.filter((t) => schema.types.find((x) => x.name === t.type)?.children.includes(item.type));
    const fields = fieldsFor(schema, item.type, item.status);

    return (
        <AppShell
            shell={shell}
            trail={
                item.parent
                    ? [
                          {
                              label: item.parent.key,
                              href: parentUrl,
                              menu: [
                                  { label: 'Open', icon: ArrowUpRight, onSelect: () => router.visit(parentUrl) },
                                  {
                                      label: 'Copy Link',
                                      icon: Link2,
                                      separated: true,
                                      onSelect: () => copy(window.location.origin + parentUrl, 'Link'),
                                  },
                                  { label: 'Copy Key', icon: Copy, onSelect: () => copy(item.parent!.key, 'Key') },
                              ],
                          },
                      ]
                    : []
            }
            title={item.key}
            titleMenu={[
                { label: 'Copy Link', icon: Link2, onSelect: () => copy(window.location.origin + url, 'Link') },
                { label: 'Copy Key', icon: Copy, onSelect: () => copy(item.key, 'Key') },
                ...commands.map((c, i) => ({
                    label: c.input ? `${c.name}…` : c.name,
                    icon: Play,
                    separated: i === 0,
                    onSelect: () => (c.input ? setRunning(c) : run(c.name, null)),
                })),
                { label: 'Delete', icon: Trash2, danger: true, separated: true, onSelect: () => setDeleting(true) },
            ]}
            actions={
                <ConfirmDialog
                    open={deleting}
                    onOpenChange={setDeleting}
                    title={`Delete ${item.key}?`}
                    description="Deleting a work item can't be undone. Its history keeps a copy."
                    confirmLabel="Delete"
                    typeToConfirm={item.key}
                    onConfirm={() =>
                        router.delete(from ? `${url}?view=${encodeURIComponent(from.name)}` : url, {
                            onError: (e) =>
                                toast.error(`Couldn't delete ${item.key}`, { description: Object.values(e).join(' ') }),
                        })
                    }
                />
            }
            keys={[['Esc', `back to ${from?.label ?? 'the board'}`]]}
        >
            <CommandDialog
                command={running}
                onClose={() => setRunning(null)}
                members={members}
                candidates={candidates}
                run={run}
            />
            <div className="flex min-h-full">
                <section className="flex min-w-0 flex-1 flex-col gap-5 border-r border-line p-4">
                    <div className="flex flex-col gap-1">
                        <div className="flex items-center gap-2 text-mute">
                            <span>{typeLabel(schema, item.type)}</span>
                            <span aria-hidden="true">·</span>
                            <span className="font-semibold text-fg">{statusLabel(schema, item.type, item.status)}</span>
                        </div>
                        <input
                            key={`title-${item.title}`}
                            className={`w-full bg-transparent px-1 py-1 -mx-1 text-xl leading-tight font-semibold ${focusRing}`}
                            defaultValue={item.title}
                            onBlur={(e) => {
                                const input = e.target;
                                if (input.value === item.title) return;
                                save({ title: input.value }, undefined, (err) => {
                                    if (err.change) input.value = item.title;
                                });
                            }}
                            onKeyDown={(e) => {
                                if (e.key === 'Escape') e.currentTarget.value = item.title;
                                if (e.key === 'Enter' || e.key === 'Escape') e.currentTarget.blur();
                            }}
                        />
                        {errors.title && <p className="text-danger">{errors.title}</p>}
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                        {wf &&
                            actionsFrom(wf, item.status).map(({ transition, to }) => (
                                <Button key={`${transition.name}-${to}`} onClick={() => move(to, transition.name)}>
                                    {transition.label}
                                </Button>
                            ))}
                        {wf &&
                            wf.statuses
                                .filter((st) => transitionsTo(wf, item.status, st.name).some((t) => !t.name))
                                .map((st) => (
                                    <Button key={st.name} onClick={() => move(st.name)}>
                                        Move to {st.label}
                                    </Button>
                                ))}
                        {commands.length > 0 && <span aria-hidden="true" className="mx-1 h-4 w-px bg-line" />}
                        {commands.map((c) => (
                            <Button key={c.name} onClick={() => (c.input ? setRunning(c) : run(c.name, null))}>
                                <Play size={14} aria-hidden="true" className="text-mute" />
                                {c.input ? `${c.name}…` : c.name}
                            </Button>
                        ))}
                    </div>

                    <Row label="Description" error={errors.description}>
                        <LongText
                            label="Description"
                            value={item.description ?? ''}
                            draftKey={`${url}/description`}
                            placeholder="Add a description"
                            onSave={(v, done, failed) => save({ description: v }, done, failed)}
                        />
                    </Row>
                    <Row label="Tags" error={errors.tags}>
                        <MultiPicker
                            label="Tags"
                            create
                            placeholder="Add a tag…"
                            options={[...new Set([...tags, ...item.tags])].map((t) => ({ value: t, label: t }))}
                            value={item.tags}
                            onChange={(next) => save({ tags: next })}
                        />
                    </Row>

                    <h2 className="mt-2 border-b border-line pb-1 font-semibold">Activity</h2>
                    <ol className="flex flex-col gap-3">
                        {history.map((c) => (
                            <HistoryEntry key={c.id} change={c} lines={describe(schema, item, c, candidates)} />
                        ))}
                    </ol>
                </section>

                <aside className="flex w-80 flex-none flex-col gap-4 p-4">
                    {parents.length > 0 && (
                        <Row label="Parent" error={errors.parent}>
                            <Picker
                                options={parents.map((t) => ({ value: String(t.id), label: `${t.key} ${t.title}` }))}
                                value={item.parent ? String(item.parent.id) : null}
                                onChange={(v) => save(v ? { parent_id: Number(v) } : { remove_parent: true })}
                            />
                            {item.parent && (
                                <Link
                                    href={parentUrl}
                                    className={`-mx-1 flex items-center gap-1 self-start px-1 text-meta text-mute hover:bg-soft hover:text-fg ${focusRing}`}
                                >
                                    Open {item.parent.key}
                                    <ArrowUpRight size={12} aria-hidden="true" />
                                </Link>
                            )}
                        </Row>
                    )}
                    {fields.map((f) =>
                        f.kind === 'computed' ? (
                            <Row key={f.name} label={f.label}>
                                <span className={computed[f.name]?.error ? 'text-danger' : ''}>
                                    {computed[f.name]?.error ?? (showValue(f, computed[f.name]?.value) || '—')}
                                </span>
                            </Row>
                        ) : (
                            <Row
                                key={f.name}
                                label={f.label + (f.required ? ' *' : '')}
                                error={errors[`fields.${f.name}`]}
                            >
                                {f.kind === 'text' && f.multiline ? (
                                    <LongText
                                        label={f.label}
                                        value={(item.fields[f.name] as string | null) ?? ''}
                                        draftKey={`${url}/fields.${f.name}`}
                                        placeholder={`Add ${f.label.toLowerCase()}`}
                                        onSave={(v, done, failed) =>
                                            save({ fields: { [f.name]: v || null } }, done, failed)
                                        }
                                    />
                                ) : (
                                    <FieldEditor
                                        field={f}
                                        item={item}
                                        members={members}
                                        candidates={candidates}
                                        save={save}
                                    />
                                )}
                            </Row>
                        ),
                    )}
                </aside>
            </div>

            <MoveDialog
                move={pending}
                onClose={() => setPending(null)}
                schema={schema}
                members={members}
                items={candidates}
                action={() => `${url}/moves`}
            />
        </AppShell>
    );
}

// Text, number and list fields save when focus leaves them, or on Enter for a
// one-line field; the rest save on change. A refused value goes back to the saved
// one, with the reason under it.
function FieldEditor({
    field,
    item,
    members,
    candidates,
    save,
}: {
    field: Field;
    item: WorkItem;
    members: UserRef[];
    candidates: WorkItemRef[];
    save: (data: Record<string, Json>, done?: () => void, failed?: (e: Record<string, string>) => void) => void;
}) {
    const stored = item.fields[field.name];
    const [value, setValue] = useState<unknown>(stored);
    const [seen, setSeen] = useState<unknown>(stored);
    const [saved, setSaved] = useState(false);
    const cancelled = useRef(false);
    if (seen !== stored) {
        setSeen(stored);
        setValue(stored);
    }
    useEffect(() => {
        if (!saved) return;
        const t = setTimeout(() => setSaved(false), 1500);
        return () => clearTimeout(t);
    }, [saved]);
    const deferred = field.kind === 'text' || field.kind === 'number' || field.kind === 'list';
    const send = (v: unknown) =>
        save(
            { fields: { [field.name]: (deferred ? toInput(field, v) : v) as Json } },
            () => setSaved(true),
            () => setValue(stored),
        );
    return (
        <div
            className="relative"
            onBlur={(e) => {
                if (!deferred || e.currentTarget.contains(e.relatedTarget as Node | null)) return;
                if (cancelled.current) {
                    cancelled.current = false;
                    setValue(stored);
                } else if (value !== stored) send(value);
            }}
            onKeyDown={(e) => {
                if (!deferred || field.kind === 'list' || !(e.target instanceof HTMLInputElement)) return;
                if (e.key === 'Escape') cancelled.current = true;
                if (e.key === 'Enter' || e.key === 'Escape') e.target.blur();
            }}
        >
            {saved && (
                <span role="status" className="absolute right-0 -top-6 flex items-center gap-1 text-meta text-mute">
                    <Check size={12} aria-hidden="true" />
                    Saved
                </span>
            )}
            <FieldInput
                field={field}
                value={deferred ? value : stored}
                members={members}
                candidates={candidates}
                onChange={(v) => (deferred ? setValue(v) : send(v))}
            />
        </div>
    );
}

// A line of history: muted words around the values, which stand out. A long
// text edit carries both versions, to show as a diff on request.
type Line = (string | { value: string } | { edited: string; before: string; after: string })[];

function describe(schema: Schema, item: WorkItem, c: Change, items: WorkItemRef[]): Line[] {
    const label = (key: string) => {
        if (key.startsWith('fields.')) return schema.fields.find((f) => f.name === key.slice(7))?.label ?? key.slice(7);
        return key[0].toUpperCase() + key.slice(1);
    };
    const value = (key: string, v: unknown) => {
        const f = key.startsWith('fields.') ? schema.fields.find((x) => x.name === key.slice(7)) : undefined;
        if (f?.kind === 'select') return showValue(f, v);
        if (f?.kind === 'work_item' && typeof v === 'number') {
            const t = items.find((x) => x.id === v);
            return t ? `${t.key} ${t.title}` : 'a deleted work item';
        }
        return Array.isArray(v) ? v.map(showOne).join(', ') : showOne(v);
    };
    const empty = (v: unknown) => v === null || v === undefined || v === '' || (Array.isArray(v) && v.length === 0);
    const changes = Object.entries(c.diff).flatMap(([k, d]): Line[] => {
        const name = label(k).toLowerCase();
        if (k === 'tags' || (Array.isArray(d.old) && Array.isArray(d.new))) {
            const before = ((d.old as unknown[]) ?? []).map(showOne);
            const after = ((d.new as unknown[]) ?? []).map(showOne);
            const one = k === 'tags' ? 'tag' : name;
            return [
                ...after.filter((x) => !before.includes(x)).map((x): Line => [`added ${one} `, { value: x }]),
                ...before.filter((x) => !after.includes(x)).map((x): Line => [`removed ${one} `, { value: x }]),
            ];
        }
        if (k === 'description' || value(k, d.old).length > 60 || value(k, d.new).length > 60) {
            const before = empty(d.old) ? '' : value(k, d.old);
            const after = empty(d.new) ? '' : value(k, d.new);
            return [[{ edited: `edited ${name}`, before, after }]];
        }
        if (empty(d.old)) return [[`set ${name} to `, { value: value(k, d.new) }]];
        if (empty(d.new)) return [[`cleared ${name}`]];
        return [[`changed ${name} from `, { value: value(k, d.old) }, ' to ', { value: value(k, d.new) }]];
    });
    switch (c.kind) {
        case 'create':
            return [['created it']];
        case 'transition': {
            const named = workflowFor(schema, item.type)?.transitions.find((t) => t.name === c.transition);
            const status = (s: string | null) => statusLabel(schema, item.type, s ?? '');
            const line: Line = ['moved from ', { value: status(c.from) }, ' to ', { value: status(c.to) }];
            if (c.transition) line.push(' through ', { value: named?.label || c.transition });
            return [line, ...changes];
        }
        default:
            return changes.length > 0 ? changes : [['updated it']];
    }
}

function ago(at: string): string {
    const then = new Date(at);
    const minutes = Math.floor((Date.now() - then.getTime()) / 60000);
    if (minutes < 1) return 'now';
    if (minutes < 60) return `${minutes}m`;
    if (minutes < 60 * 24) return `${Math.floor(minutes / 60)}h`;
    if (minutes < 60 * 24 * 7) return `${Math.floor(minutes / 60 / 24)}d`;
    const sameYear = then.getFullYear() === new Date().getFullYear();
    return then.toLocaleDateString(undefined, {
        month: 'short',
        day: 'numeric',
        year: sameYear ? undefined : 'numeric',
    });
}

function HistoryEntry({ change, lines }: { change: Change; lines: Line[] }) {
    const [open, setOpen] = useState<Set<string>>(new Set());
    const toggle = (id: string) =>
        setOpen((prev) => {
            const next = new Set(prev);
            if (next.has(id)) next.delete(id);
            else next.add(id);
            return next;
        });
    const edits = lines.flatMap((line, l) =>
        line.flatMap((part, i) => (typeof part === 'object' && 'edited' in part ? [{ id: `${l}:${i}`, ...part }] : [])),
    );
    const source = change.source;
    const automation = source.kind === 'user' ? null : (source.name ?? `the ${source.kind}`);
    const at = { job: 'Scheduled job', hook: 'Hook', command: 'Command' }[source.kind];
    const who = change.actor ?? automation ?? 'Hectic';
    const Icon = change.actor ? null : source.kind === 'job' ? Clock : Zap;
    const initials = who
        .split(/\s+/)
        .slice(0, 2)
        .map((w) => w[0]?.toUpperCase())
        .join('');
    const render = (line: Line, l: number) =>
        line.map((part, i) =>
            typeof part === 'string' ? (
                part
            ) : 'value' in part ? (
                <span key={i} className="text-fg">
                    {part.value}
                </span>
            ) : (
                <button
                    key={i}
                    type="button"
                    aria-expanded={open.has(`${l}:${i}`)}
                    onClick={() => toggle(`${l}:${i}`)}
                    className={`inline-flex cursor-pointer items-center gap-1 hover:bg-soft hover:text-fg ${focusRing}`}
                >
                    {part.edited}
                    <ChevronRight
                        size={14}
                        aria-hidden="true"
                        className={`transition-transform ${open.has(`${l}:${i}`) ? 'rotate-90' : ''}`}
                    />
                </button>
            ),
        );
    return (
        <li className="flex gap-2">
            <span
                aria-hidden="true"
                className="flex h-5 w-5 flex-none items-center justify-center bg-soft text-meta font-semibold text-mute"
            >
                {Icon ? <Icon size={12} /> : initials}
            </span>
            <div className="flex min-w-0 flex-1 flex-col gap-0.5 text-mute">
                <div className="flex items-baseline gap-3">
                    <span className="min-w-0 flex-1">
                        <span className="font-semibold text-fg" title={change.actor ? undefined : at}>
                            {who}
                        </span>{' '}
                        {render(lines[0], 0)}
                        {change.actor && automation && (
                            <>
                                {' '}
                                · by <span title={at}>{automation}</span>
                            </>
                        )}
                    </span>
                    <time
                        dateTime={change.createdAt}
                        title={new Date(change.createdAt).toLocaleString()}
                        className="flex-none text-meta"
                    >
                        {ago(change.createdAt)}
                    </time>
                </div>
                {lines.slice(1).map((line, i) => (
                    <span key={i}>{render(line, i + 1)}</span>
                ))}
                {edits
                    .filter((e) => open.has(e.id))
                    .map((e) => (
                        <TextChange key={e.id} before={e.before} after={e.after} />
                    ))}
                {change.comment && (
                    <p className="mt-1 bg-soft px-2 py-1 whitespace-pre-wrap text-fg">{change.comment}</p>
                )}
                {change.failures?.map((f) => (
                    <p key={f.line} className="text-danger">
                        The after hook at line {f.line} failed: {f.message}
                    </p>
                ))}
            </div>
        </li>
    );
}

function TextChange({ before, after }: { before: string; after: string }) {
    return (
        <p className="mt-1 bg-soft px-2 py-1 whitespace-pre-wrap text-fg">
            {diffWords(before, after).map(([kind, text], i) =>
                kind === 'same' ? (
                    text
                ) : kind === 'removed' ? (
                    <del key={i} className="bg-removed">
                        {text}
                    </del>
                ) : (
                    <ins key={i} className="bg-added no-underline">
                        {text}
                    </ins>
                ),
            )}
        </p>
    );
}

function diffWords(before: string, after: string): ['same' | 'removed' | 'added', string][] {
    return diffWordsWithSpace(before, after).map((c) => [c.added ? 'added' : c.removed ? 'removed' : 'same', c.value]);
}

// Asks for a command's input, then runs it.
function CommandDialog({
    command,
    onClose,
    members,
    candidates,
    run,
}: {
    command: Command | null;
    onClose: () => void;
    members: UserRef[];
    candidates: WorkItemRef[];
    run: (name: string, input: Json, onError: (e: Record<string, string>) => void) => void;
}) {
    const [value, setValue] = useState<unknown>(null);
    const [errors, setErrors] = useState<Record<string, string>>({});
    const [seen, setSeen] = useState<Command | null>(null);
    if (command !== seen) {
        setSeen(command);
        setValue(null);
        setErrors({});
    }
    const input = command?.input;
    return (
        <Modal open={command !== null} onOpenChange={(o) => !o && onClose()} title={command?.name ?? ''}>
            {command && input && (
                <form
                    className="flex flex-col gap-3"
                    onSubmit={(e) => {
                        e.preventDefault();
                        run(command.name, toInput(input, value) as Json, setErrors);
                    }}
                >
                    <Row label={input.label} error={errors.input}>
                        <FieldInput
                            field={input}
                            value={value}
                            onChange={(v) => setValue(asDisplay(input, v))}
                            members={members}
                            candidates={candidates}
                        />
                    </Row>
                    {errors.change && <p className="text-danger">{errors.change}</p>}
                    <div className="flex justify-end">
                        <Button type="submit" variant="primary" hint="↵">
                            Run
                        </Button>
                    </div>
                </form>
            )}
        </Modal>
    );
}

// An editor's output (ids) in the form it reads back: { id } objects.
function asDisplay(field: Field, v: unknown): unknown {
    if (field.kind !== 'user' && field.kind !== 'work_item') return v;
    if (Array.isArray(v)) return v.map((id) => ({ id }));
    return typeof v === 'number' ? { id: v } : null;
}
