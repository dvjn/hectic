import { ChevronRight, Clock, Zap } from 'lucide-react';
import { diffWordsWithSpace } from 'diff';

import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { initials } from '@/components/initials';
import { showOne, showValue } from '@/components/FieldInput';
import { statusLabel, workflowFor } from '@/components/schema';

import { Button } from '@/components/ui/button';
import { focusRing } from '@/components/ui/styles';

import type { Schema, WorkItem, WorkItemRef } from '@/types';
import { ago } from '@/components/time';

export interface Change {
    id: number;
    kind: string;
    from: string | null;
    to: string | null;
    transition: string | null;
    diff: Record<string, { old: unknown; new: unknown }>;
    comment: string | null;
    // Who made it, as an id among the page's people.
    actor?: number;
    createdAt: string;
    source: { kind: string; view?: string; name?: string; app?: string };
    failures?: { line: number; message: string }[];
}

// A line of history: muted words around the values, which stand out, and the
// work items, which open. A long text edit carries both versions, to show as a
// diff on request.
type Part =
    | string
    | { value: string; title?: string }
    | { item: WorkItemRef }
    | { edited: string; before: string; after: string };
type Line = Part[];

export function describe(schema: Schema, item: WorkItem, c: Change, { items, people }: HistoryPage): Line[] {
    const label = (key: string) => {
        if (key.startsWith('fields.')) return schema.fields.find((f) => f.name === key.slice(7))?.label ?? key.slice(7);
        return key[0].toUpperCase() + key.slice(1);
    };
    const value = (key: string, v: unknown): string => {
        const f = key.startsWith('fields.') ? schema.fields.find((x) => x.name === key.slice(7)) : undefined;
        if (f?.kind === 'select') return showValue(f, v);
        return Array.isArray(v) ? v.map(showOne).join(', ') : showOne(v);
    };
    const kindOf = (key: string) =>
        key === 'parent' ? 'work_item' : schema.fields.find((x) => `fields.${x.name}` === key)?.kind;
    // Work items and people are ids, shown by what the page knows of them.
    const isRef = (key: string) => ['work_item', 'user'].includes(kindOf(key) ?? '');
    const itemPart = (id: unknown): Part => {
        const ref = items.find((x) => x.id === id);
        return ref ? { item: ref } : { value: 'a deleted work item' };
    };
    const personPart = (id: unknown): Part => {
        const person = people.find((x) => x.id === id);
        return person ? { value: person.name, title: `@${person.handle}` } : { value: 'a deleted account' };
    };
    const part = (key: string, v: unknown): Part =>
        kindOf(key) === 'work_item' ? itemPart(v) : kindOf(key) === 'user' ? personPart(v) : { value: value(key, v) };
    const empty = (v: unknown) => v === null || v === undefined || v === '' || (Array.isArray(v) && v.length === 0);
    const changes = Object.entries(c.diff).flatMap(([k, d]): Line[] => {
        const name = label(k).toLowerCase();
        if (k === 'tags' || Array.isArray(d.old) || Array.isArray(d.new)) {
            const before = (d.old as unknown[]) ?? [];
            const after = (d.new as unknown[]) ?? [];
            if (kindOf(k) === 'work_item')
                return [
                    ...after.filter((x) => !before.includes(x)).map((x): Line => ['added ', part(k, x), ` to ${name}`]),
                    ...before
                        .filter((x) => !after.includes(x))
                        .map((x): Line => ['removed ', part(k, x), ` from ${name}`]),
                ];
            const one = k === 'tags' ? 'tag' : name;
            return [
                ...after.filter((x) => !before.includes(x)).map((x): Line => [`added ${one} `, part(k, x)]),
                ...before.filter((x) => !after.includes(x)).map((x): Line => [`removed ${one} `, part(k, x)]),
            ];
        }
        if (k === 'description' || (!isRef(k) && (value(k, d.old).length > 60 || value(k, d.new).length > 60))) {
            const before = empty(d.old) ? '' : value(k, d.old);
            const after = empty(d.new) ? '' : value(k, d.new);
            return [[{ edited: `edited ${name}`, before, after }]];
        }
        if (empty(d.old)) return [[`set ${name} to `, part(k, d.new)]];
        if (empty(d.new)) return [[`cleared ${name}`]];
        return [[`changed ${name} from `, part(k, d.old), ' to ', part(k, d.new)]];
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

export function HistoryEntry({
    change,
    lines,
    actor,
    base,
}: {
    change: Change;
    lines: Line[];
    actor?: Person;
    base: string;
}) {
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
    const who = actor?.name ?? automation ?? 'Hectic';
    const Icon = actor ? null : source.kind === 'job' ? Clock : Zap;
    const render = (line: Line, l: number) =>
        line.map((part, i) =>
            typeof part === 'string' ? (
                part
            ) : 'value' in part ? (
                <span key={i} title={part.title} className="text-fg">
                    {part.value}
                </span>
            ) : 'item' in part ? (
                <Link
                    key={i}
                    href={`${base}/items/${part.item.key}`}
                    title={part.item.title}
                    className={`text-fg underline decoration-mute underline-offset-4 hover:bg-soft ${focusRing}`}
                >
                    {part.item.key}
                </Link>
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
                {Icon ? <Icon size={12} /> : initials(who)}
            </span>
            <div className="flex min-w-0 flex-1 flex-col gap-0.5 text-mute">
                <div className="flex items-baseline gap-3">
                    <span className="min-w-0 flex-1">
                        <span className="font-semibold text-fg" title={actor ? `@${actor.handle}` : at}>
                            {who}
                        </span>{' '}
                        {render(lines[0], 0)}
                        {actor && automation && (
                            <>
                                {' '}
                                · by <span title={at}>{automation}</span>
                            </>
                        )}
                        {source.app && <> · via {source.app}</>}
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

interface Person {
    id: number;
    name: string;
    handle: string;
}

export interface HistoryPage {
    changes: Change[];
    items: WorkItemRef[];
    people: Person[];
    older: boolean;
}

/** A work item's activity: its changes, newest first, 50 at a time. */
export function History({
    schema,
    item,
    history,
    base,
}: {
    schema: Schema;
    item: WorkItem;
    history: HistoryPage;
    base: string;
}) {
    const [loading, setLoading] = useState(false);
    const last = history.changes[history.changes.length - 1];
    const showOlder = () => {
        setLoading(true);
        router.reload({
            only: ['history'],
            data: { before: last.id },
            preserveUrl: true,
            onFinish: () => setLoading(false),
        });
    };
    return (
        <div className="flex flex-col gap-3">
            <ol className="flex flex-col gap-3">
                {history.changes.map((c) => (
                    <HistoryEntry
                        key={c.id}
                        change={c}
                        lines={describe(schema, item, c, history)}
                        actor={history.people.find((x) => x.id === c.actor)}
                        base={base}
                    />
                ))}
            </ol>
            {history.older && last && (
                <Button onClick={showOlder} disabled={loading} className="self-start">
                    Show Older
                </Button>
            )}
        </div>
    );
}
