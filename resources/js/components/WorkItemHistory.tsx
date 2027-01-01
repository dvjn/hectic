import { ChevronRight, Clock, Zap } from 'lucide-react';
import { diffWordsWithSpace } from 'diff';

import { router } from '@inertiajs/react';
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
    actor?: string;
    createdAt: string;
    source: { kind: string; view?: string; name?: string; app?: string };
    failures?: { line: number; message: string }[];
}

// A line of history: muted words around the values, which stand out. A long
// text edit carries both versions, to show as a diff on request.
type Line = (string | { value: string } | { edited: string; before: string; after: string })[];

export function describe(schema: Schema, item: WorkItem, c: Change, { items, people }: HistoryPage): Line[] {
    const label = (key: string) => {
        if (key.startsWith('fields.')) return schema.fields.find((f) => f.name === key.slice(7))?.label ?? key.slice(7);
        return key[0].toUpperCase() + key.slice(1);
    };
    const value = (key: string, v: unknown): string => {
        const f = key.startsWith('fields.') ? schema.fields.find((x) => x.name === key.slice(7)) : undefined;
        if (f?.kind === 'user' && Array.isArray(v)) return v.map((x) => value(key, x)).join(', ');
        if (f?.kind === 'user' && typeof v === 'number')
            return people.find((x) => x.id === v)?.name ?? 'a deleted account';
        if (f?.kind === 'select') return showValue(f, v);
        if (f?.kind === 'work_item' && typeof v === 'number') {
            const t = items.find((x) => x.id === v);
            return t ? `${t.key} ${t.title}` : 'a deleted work item';
        }
        return Array.isArray(v) ? v.map(showOne).join(', ') : showOne(v);
    };
    const empty = (v: unknown) => v === null || v === undefined || v === '' || (Array.isArray(v) && v.length === 0);
    const changes = Object.entries(c.diff).flatMap(([k, d]): Line[] => {
        if (k.startsWith('links.')) {
            const [, name, inverse] = k.split('.');
            const kind = schema.links.find((x) => x.name === name);
            const other = items.find((x) => x.id === (d.new ?? d.old));
            return [
                [
                    `${d.new ? 'added' : 'removed'} link `,
                    { value: `${(inverse ? kind?.inverse : kind?.label) || name}` },
                    ' ',
                    { value: other ? `${other.key} ${other.title}` : 'a deleted work item' },
                ],
            ];
        }
        const name = label(k).toLowerCase();
        if (k === 'tags' || (Array.isArray(d.old) && Array.isArray(d.new))) {
            const before = ((d.old as unknown[]) ?? []).map((x) => value(k, x));
            const after = ((d.new as unknown[]) ?? []).map((x) => value(k, x));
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

export function HistoryEntry({ change, lines }: { change: Change; lines: Line[] }) {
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
                {Icon ? <Icon size={12} /> : initials(who)}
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

export interface HistoryPage {
    changes: Change[];
    items: WorkItemRef[];
    people: { id: number; name: string }[];
    older: boolean;
}

/** A work item's activity: its changes, newest first, 50 at a time. */
export function History({ schema, item, history }: { schema: Schema; item: WorkItem; history: HistoryPage }) {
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
                    <HistoryEntry key={c.id} change={c} lines={describe(schema, item, c, history)} />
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
