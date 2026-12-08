import { ChevronRight, Plus } from 'lucide-react';
import { Link, router } from '@inertiajs/react';
import { useEffect, useMemo, useState } from 'react';
import { AppShell } from '@/layouts/AppShell';
import { showValue } from '@/components/FieldInput';
import { moveForm, statusLabel, transitionsTo, typeLabel, workflowFor } from '@/components/schema';
import { MoveDialog, NewWorkItemDialog, type NewWorkItemDraft, type PendingMove } from '@/components/WorkItemDialogs';
import { focusRing } from '@/components/ui/styles';
import { WorkItemNav, WorkItemNavItem } from '@/components/ui/work-item-nav';
import { useKeys } from '@/components/keys';
import { rememberView } from '@/components/lastView';
import { Button } from '@/components/ui/button';
import { Modal } from '@/components/ui/dialog';
import { toast } from '@/components/ui/toast';
import type { Json, Schema, Shell, WorkItem, Transition, UserRef } from '@/types';

// What a drop sets besides status.
interface Drop {
    fields?: Record<string, Json>;
    parent_id?: number;
}

interface Group {
    label: string;
    statuses?: string[] | null;
    drop: Drop | null;
}

// A way into a status: the transition and the status it's taken to.
interface Way {
    t: Transition;
    to: string;
}

// What dropping a card in a cell can do: set `edit`, and move through one of
// `ways`, or keep the card's status when `keep` is set.
interface Plan {
    edit: Drop;
    ways: Way[];
    keep: boolean;
}

// A drop's choices, in order: keeping the status (null), then each way.
const choices = (plan: Plan): (Way | null)[] => [...(plan.keep ? [null] : []), ...plan.ways];

interface Board {
    columns: Group[];
    lanes: Group[];
    swimlanes: boolean;
    cells: number[][][];
}

// Creating in a place (a section, a board cell): the view's first new button,
// for places that hold its type's first status.
interface Create {
    label: string;
    initial: string;
}

const holds = (statuses: string[] | null | undefined, status: string) => !statuses || statuses.includes(status);

// A list's section: its work items in the view's order, and the work item it stands
// for when the list is split by parent or a work item field.
interface Section extends Group {
    item?: WorkItem;
    items: number[];
}

interface Props extends Shell {
    view: {
        name: string;
        label: string;
        layout: 'board' | 'list' | 'backlog';
        show: string[] | null;
        sectionShow?: string[] | null;
        new: string[];
    };
    schema: Schema;
    members: UserRef[];
    items: WorkItem[];
    board?: Board;
    sections?: Section[];
}

export default function Show({ view, schema, members, items, board, sections, ...shell }: Props) {
    const base = `/w/${shell.workspace.slug}/${schema.key}`;
    const [creating, setCreating] = useState<NewWorkItemDraft | null>(null);
    const [pending, setPending] = useState<PendingMove | null>(null);
    const [choosing, setChoosing] = useState<{ item: WorkItem; plan: Plan } | null>(null);
    // Work items the page shows, to show prefilled ids in the New dialog by.
    const refs = useMemo(
        () =>
            [...items, ...(sections ?? []).flatMap((x) => (x.item ? [x.item] : []))].map((t) => ({
                id: t.id,
                key: t.key,
                title: t.title,
                type: t.type,
            })),
        [items, sections],
    );
    const firstType =
        schema.types.find((t) => items.some((x) => x.type === t.name))?.name ?? schema.types[0]?.name ?? '';

    const first = view.new[0];
    const newLabel = view.new.length === 1 ? `New ${typeLabel(schema, first)}` : 'New Work Item';
    const start = (at?: Drop | null) =>
        setCreating({
            type: first ?? firstType,
            title: '',
            types: view.new.length ? view.new : undefined,
            fields: at?.fields,
            parent_id: at?.parent_id ?? undefined,
        });
    const create: Create | null = first
        ? { label: newLabel, initial: workflowFor(schema, first)?.initial ?? '' }
        : null;

    const keys = useMemo(
        () => ({
            c: () => start(),
            ...Object.fromEntries(
                shell.views.slice(0, 9).map((v, i) => [String(i + 1), () => router.visit(`${base}/views/${v.name}`)]),
            ),
        }),
        [base, firstType, first, view.new, shell.views],
    );
    useKeys(keys);
    useEffect(() => rememberView(base, view.name), [base, view.name]);

    // A refusal names what was refused: the config's message gives only the reason.
    const fail = (what: string) => (e: Record<string, string>) =>
        toast.error(`Couldn't ${what}`, { description: Object.values(e).join(' ') });

    // The ways from the card's status into any of these. An unnamed transition
    // is what the server picks without `via`, so only the first one counts.
    const waysInto = (item: WorkItem, statuses: string[]): Way[] => {
        const wf = workflowFor(schema, item.type);
        if (!wf) return [];
        return statuses.flatMap((to) => {
            const all = transitionsTo(wf, item.status, to);
            return all.filter((t) => t.name || t === all.find((x) => !x.name)).map((t) => ({ t, to }));
        });
    };

    const edit = (item: WorkItem, d: Drop) => {
        const body: Record<string, Json> = { view: view.name };
        if (d.fields) body.fields = d.fields;
        if (d.parent_id !== undefined) body.parent_id = d.parent_id;
        if (Object.keys(body).length > 1) {
            router.patch(`${base}/items/${item.key}`, body, {
                preserveScroll: true,
                onError: fail(`update ${item.key}`),
            });
        }
    };

    const move = (item: WorkItem, d: Drop, { t, to }: Way) => {
        const names = moveForm(t, item);
        if (names.length > 0) {
            setPending({ item, to, options: [t], names });
            return;
        }
        router.post(
            `${base}/items/${item.key}/moves`,
            { to, via: t.name, fields: d.fields ?? {}, view: view.name },
            {
                preserveScroll: true,
                onError: fail(`move ${item.key} to ${statusLabel(schema, item.type, to)}`),
            },
        );
    };

    const run = (item: WorkItem, plan: Plan, way: Way | null) => {
        if (way) move(item, plan.edit, way);
        else edit(item, plan.edit);
    };

    const drop = (item: WorkItem, plan: Plan) => {
        const options = choices(plan);
        if (options.length === 1) run(item, plan, options[0]);
        else setChoosing({ item, plan });
    };

    return (
        <AppShell
            shell={shell}
            view={view.name}
            actions={
                <Button variant="primary" hint="C" onClick={() => keys.c()}>
                    {newLabel}
                </Button>
            }
            keys={[
                ['C', newLabel.toLowerCase()],
                [`1–${Math.min(shell.views.length, 9)}`, 'views'],
            ]}
        >
            <div className="flex flex-col">
                {board ? (
                    <BoardView
                        schema={schema}
                        items={items}
                        board={board}
                        show={view.show}
                        base={base}
                        waysInto={waysInto}
                        onDrop={drop}
                        create={create}
                        onCreate={(at) => start(at)}
                    />
                ) : sections ? (
                    <SectionsView
                        schema={schema}
                        items={items}
                        sections={sections}
                        show={view.show}
                        base={base}
                        storage={`sections:${base}:${view.name}`}
                        headings={view.sectionShow ?? []}
                        waysInto={waysInto}
                        onDrop={drop}
                        create={create}
                        onCreate={(at) => start(at)}
                    />
                ) : (
                    <ListView schema={schema} items={items} show={view.show} base={base} />
                )}
            </div>

            <NewWorkItemDialog
                open={creating !== null}
                onClose={() => setCreating(null)}
                schema={schema}
                members={members}
                items={refs}
                action={`${base}/items`}
                draft={creating ?? undefined}
            />
            <DropDialog
                choosing={choosing}
                onClose={() => setChoosing(null)}
                schema={schema}
                onChoose={(way) => {
                    if (!choosing) return;
                    setChoosing(null);
                    run(choosing.item, choosing.plan, way);
                }}
            />
            <MoveDialog
                move={pending}
                onClose={() => setPending(null)}
                schema={schema}
                members={members}
                items={refs}
                action={(t) => `${base}/items/${t.key}/moves`}
                view={view.name}
            />
        </AppShell>
    );
}

// A section heading's detail: dates read with their field's label ("Ends
// Dec 10, 2026"), since a bare date doesn't say which one it is.
function detail(schema: Schema, item: WorkItem, name: string): string {
    const v = attribute(schema, item, name);
    const field = schema.fields.find((f) => f.name === name);
    return v && field?.kind === 'date' ? `${field.label} ${v}` : v;
}

function attribute(schema: Schema, item: WorkItem, name: string): string {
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

function labelOf(schema: Schema, name: string): string {
    const f = schema.fields.find((x) => x.name === name);
    if (f) return f.label;
    return name.replace(/_/g, ' ').replace(/^./, (c) => c.toUpperCase());
}

function BoardView({
    schema,
    items,
    board,
    show,
    base,
    waysInto,
    onDrop,
    create,
    onCreate,
}: {
    schema: Schema;
    items: WorkItem[];
    board: Board;
    show: string[] | null;
    base: string;
    waysInto: (item: WorkItem, statuses: string[]) => Way[];
    onDrop: (item: WorkItem, plan: Plan) => void;
    create: Create | null;
    onCreate: (at: Drop | null) => void;
}) {
    const byId = new Map(items.map((t) => [t.id, t]));
    const [dragging, setDragging] = useState<{ item: WorkItem; lane: number; column: number } | null>(null);
    const [over, setOver] = useState<string | null>(null);
    const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
    const toggle = (label: string) =>
        setCollapsed((prev) => {
            const next = new Set(prev);
            if (next.has(label)) next.delete(label);
            else next.add(label);
            return next;
        });
    const counts = board.columns.map((_, j) => board.cells.reduce((n, lane) => n + lane[j].length, 0));
    // The last column closes with a line just outside it, which the board clips
    // when the columns reach its edge, so it shows only beside spare space.
    const edge = 'last:border-r-0 last:shadow-edge';
    const grid = {
        gridTemplateColumns: `repeat(${board.columns.length}, minmax(14rem, 24rem))`,
    };

    // What dropping the dragged card in a cell can do, or null if it can't go there.
    const target = (lane: number, column: number): Plan | null => {
        if (!dragging) return null;
        const { item } = dragging;
        const col = board.columns[column];
        const row = board.lanes[lane];
        const edit: Drop = {};
        if (column !== dragging.column && col.drop) Object.assign(edit, col.drop);
        if (lane !== dragging.lane && row.drop) {
            edit.fields = { ...edit.fields, ...row.drop.fields };
            if (row.drop.parent_id !== undefined) edit.parent_id = row.drop.parent_id;
        }
        // The statuses the card may end in: the column's, narrowed by the lane's
        // when the card changes lane.
        let statuses = col.statuses;
        if (lane !== dragging.lane && row.statuses) {
            statuses = statuses ? statuses.filter((st) => row.statuses!.includes(st)) : row.statuses;
        }
        const keep = !statuses || statuses.includes(item.status);
        const ways = statuses
            ? waysInto(
                  item,
                  statuses.filter((st) => st !== item.status),
              )
            : [];
        if (!keep && ways.length === 0) return null;
        return { edit, ways, keep };
    };

    const creatable = (i: number, j: number) =>
        !!create && holds(board.columns[j].statuses, create.initial) && holds(board.lanes[i].statuses, create.initial);
    const laneColumn = (i: number) => board.columns.findIndex((_, j) => creatable(i, j));
    const createIn = (i: number, j: number) =>
        onCreate({
            fields: { ...board.columns[j].drop?.fields, ...board.lanes[i].drop?.fields },
            parent_id: board.lanes[i].drop?.parent_id ?? board.columns[j].drop?.parent_id,
        });

    return (
        <WorkItemNav aria-label="Work Items" className="min-w-min overflow-x-clip">
            {/* The line under the headers runs the full width, like the swimlane bars; the
                cover above hides whatever an overscroll bounce moves over the stuck header. */}
            <div
                className="sticky top-0 z-10 grid bg-bg before:absolute before:inset-x-0 before:bottom-full before:h-screen before:bg-bg after:absolute after:inset-x-0 after:bottom-0 after:h-px after:bg-line"
                style={grid}
            >
                {board.columns.map((c, j) => (
                    <header
                        key={c.label}
                        className={`group flex h-control items-center gap-2 border-r border-b border-line pr-1 pl-4 ${edge}`}
                    >
                        <span className="font-semibold">{c.label}</span>
                        <span className="flex-1 text-mute">{counts[j]}</span>
                        {!board.swimlanes && creatable(0, j) && (
                            <AddButton label={`${create!.label} in ${c.label}`} onClick={() => createIn(0, j)} />
                        )}
                    </header>
                ))}
            </div>
            {board.lanes.map((lane, i) => (
                <div key={i} className="border-b border-line">
                    {board.swimlanes && (
                        <div className="group sticky left-0 flex h-control items-center border-b border-line bg-soft pr-1">
                            <button
                                type="button"
                                aria-expanded={!collapsed.has(lane.label)}
                                onClick={() => toggle(lane.label)}
                                className={`flex h-control flex-1 cursor-pointer items-center gap-2 px-4 text-left ${focusRing}`}
                            >
                                <span className="font-semibold">{lane.label}</span>
                                <span className="text-mute">{board.cells[i].reduce((n, c) => n + c.length, 0)}</span>
                                <ChevronRight
                                    size={14}
                                    aria-hidden="true"
                                    className={`text-mute transition-transform ${collapsed.has(lane.label) ? '' : 'rotate-90'}`}
                                />
                            </button>
                            {laneColumn(i) !== -1 && (
                                <AddButton
                                    label={`${create!.label} in ${lane.label}`}
                                    onClick={() => createIn(i, laneColumn(i))}
                                />
                            )}
                        </div>
                    )}
                    <div className="-mb-px grid" style={grid} hidden={collapsed.has(lane.label)}>
                        {board.columns.map((_, j) => {
                            const id = `${i}:${j}`;
                            const d = target(i, j);
                            return (
                                <section
                                    key={j}
                                    onDragOver={(e) => {
                                        if (!d) return;
                                        e.preventDefault();
                                        setOver(id);
                                    }}
                                    onDragLeave={(e) => {
                                        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOver(null);
                                    }}
                                    onDrop={(e) => {
                                        e.preventDefault();
                                        setOver(null);
                                        if (dragging && d) onDrop(dragging.item, d);
                                    }}
                                    className={`relative min-h-16 border-r border-line transition-opacity ${edge} ${over === id ? 'bg-accent-soft' : ''} ${dragging && !d ? 'opacity-40' : ''}`}
                                >
                                    {board.cells[i][j].map((workItemId) => {
                                        const t = byId.get(workItemId);
                                        if (!t) return null;
                                        return (
                                            <WorkItemNavItem
                                                key={t.id}
                                                value={String(t.id)}
                                                draggable
                                                onClick={() => justDragged() || router.visit(`${base}/items/${t.key}`)}
                                                onDragStart={() => setDragging({ item: t, lane: i, column: j })}
                                                onDragEnd={() => {
                                                    setDragging(null);
                                                    dragEnded = Date.now();
                                                }}
                                                className={`flex w-full cursor-pointer flex-col gap-1 border-b border-line px-4 py-2.5 text-left hover:bg-soft ${focusRing}`}
                                            >
                                                <span className="flex items-center gap-2 text-meta text-mute">
                                                    <span>{t.key}</span>
                                                    <span>{typeLabel(schema, t.type)}</span>
                                                </span>
                                                <span className="leading-snug">{t.title}</span>
                                                {show && show.length > 0 && (
                                                    <span className="flex flex-wrap gap-x-3 text-meta text-mute">
                                                        {show.map((name) => {
                                                            const v = attribute(schema, t, name);
                                                            return v ? <span key={name}>{v}</span> : null;
                                                        })}
                                                    </span>
                                                )}
                                            </WorkItemNavItem>
                                        );
                                    })}
                                </section>
                            );
                        })}
                    </div>
                </div>
            ))}
        </WorkItemNav>
    );
}

function ListView({
    schema,
    items,
    show,
    base,
}: {
    schema: Schema;
    items: WorkItem[];
    show: string[] | null;
    base: string;
}) {
    const columns = (show ?? []).filter((n) => n !== 'title' && n !== 'key');
    return (
        <table className="w-full border-collapse">
            <thead>
                <tr className="h-control border-b border-line text-left text-mute">
                    <th className="w-px pr-6 pl-4 font-normal whitespace-nowrap">Key</th>
                    <th className="pr-4 font-normal">Title</th>
                    {columns.map((n) => (
                        <th key={n} className="pr-4 font-normal">
                            {labelOf(schema, n)}
                        </th>
                    ))}
                </tr>
            </thead>
            <WorkItemNav aria-label="Work Items" render={<tbody />}>
                {items.length === 0 && (
                    <tr>
                        <td colSpan={columns.length + 2} className="px-4 py-8 text-mute">
                            No items match this view.
                        </td>
                    </tr>
                )}
                {items.map((t) => (
                    <WorkItemNavItem
                        key={t.id}
                        value={String(t.id)}
                        render={<tr />}
                        onClick={() => router.visit(`${base}/items/${t.key}`)}
                        onKeyDown={(e) => e.key === 'Enter' && router.visit(`${base}/items/${t.key}`)}
                        className={`h-control cursor-pointer border-b border-line hover:bg-soft ${focusRing}`}
                    >
                        <td className="pr-6 pl-4 whitespace-nowrap text-mute">{t.key}</td>
                        <td className="pr-4">{t.title}</td>
                        {columns.map((n) => (
                            <td key={n} className="pr-4 text-mute">
                                {attribute(schema, t, n)}
                            </td>
                        ))}
                    </WorkItemNavItem>
                ))}
            </WorkItemNav>
        </table>
    );
}

// Which sections the viewer has collapsed, kept in this browser.
function useCollapsed(key: string) {
    const [collapsed, setCollapsed] = useState<Set<string>>(() => {
        try {
            return new Set(JSON.parse(localStorage.getItem(key) ?? '[]') as string[]);
        } catch {
            return new Set();
        }
    });
    const toggle = (label: string) =>
        setCollapsed((prev) => {
            const next = new Set(prev);
            if (next.has(label)) next.delete(label);
            else next.add(label);
            try {
                localStorage.setItem(key, JSON.stringify([...next]));
            } catch {
                // Private windows may refuse storage; collapsing still works until reload.
            }
            return next;
        });
    return [collapsed, toggle] as const;
}

function SectionsView({
    schema,
    items,
    sections,
    show,
    base,
    storage,
    headings,
    waysInto,
    onDrop,
    create,
    onCreate,
}: {
    schema: Schema;
    items: WorkItem[];
    sections: Section[];
    show: string[] | null;
    base: string;
    storage: string;
    headings: string[];
    waysInto: (item: WorkItem, statuses: string[]) => Way[];
    onDrop: (item: WorkItem, plan: Plan) => void;
    create: Create | null;
    onCreate: (at: Drop | null) => void;
}) {
    const byId = new Map(items.map((t) => [t.id, t]));
    const [collapsed, toggle] = useCollapsed(storage);
    const [dragging, setDragging] = useState<{ item: WorkItem; from: number } | null>(null);
    const [over, setOver] = useState<number | null>(null);
    const columns = (show ?? []).filter((n) => n !== 'title' && n !== 'key');
    const span = columns.length + 2;
    const total = schema.fields.find((f) => f.kind === 'number' && show?.includes(f.name));
    const target = (to: number): Plan | null => {
        if (!dragging || to === dragging.from) return null;
        const { item } = dragging;
        const s = sections[to];
        if (!s.drop && !s.statuses) return null;
        const keep = !s.statuses || s.statuses.includes(item.status);
        const ways = s.statuses
            ? waysInto(
                  item,
                  s.statuses.filter((st) => st !== item.status),
              )
            : [];
        if (!keep && ways.length === 0) return null;
        return { edit: s.drop ?? {}, ways, keep };
    };

    return (
        <WorkItemNav aria-label="Work Items" render={<table className="w-full border-collapse" />}>
            <thead>
                <tr className="h-control border-b border-line text-left text-mute">
                    <th className="w-px pr-6 pl-4 font-normal whitespace-nowrap">Key</th>
                    <th className="pr-4 font-normal">Title</th>
                    {columns.map((n) => (
                        <th key={n} className="pr-4 font-normal">
                            {labelOf(schema, n)}
                        </th>
                    ))}
                </tr>
            </thead>
            {sections.map((s, i) => {
                const sum = total
                    ? s.items.reduce((n, id) => {
                          const v = byId.get(id)?.fields[total.name];
                          return n + (typeof v === 'number' ? v : 0);
                      }, 0)
                    : null;
                const plan = target(i);
                const open = !collapsed.has(s.label);
                return (
                    <tbody
                        key={s.label}
                        onDragOver={(e) => {
                            if (!plan) return;
                            e.preventDefault();
                            setOver(i);
                        }}
                        onDragLeave={(e) => {
                            if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOver(null);
                        }}
                        onDrop={(e) => {
                            e.preventDefault();
                            setOver(null);
                            if (dragging && plan) onDrop(dragging.item, plan);
                        }}
                        className={`transition-opacity ${over === i ? 'bg-accent-soft' : ''} ${dragging && !plan && dragging.from !== i ? 'opacity-40' : ''}`}
                    >
                        <tr className="group border-b border-line bg-soft">
                            <td colSpan={span} className="p-0">
                                <div className="flex min-h-control items-center gap-x-3 pr-1 pl-4">
                                    {s.item && headings.includes('key') && (
                                        <span className="text-mute">{s.item.key}</span>
                                    )}
                                    {s.item ? (
                                        <Link
                                            href={`${base}/items/${s.item.key}`}
                                            className={`font-semibold hover:text-accent-text hover:underline ${focusRing}`}
                                        >
                                            {s.label}
                                        </Link>
                                    ) : (
                                        <span className="font-semibold">{s.label}</span>
                                    )}
                                    <button
                                        type="button"
                                        aria-expanded={open}
                                        aria-label={`${open ? 'Collapse' : 'Expand'} ${s.label}`}
                                        onClick={() => toggle(s.label)}
                                        className={`flex min-h-control min-w-0 flex-1 cursor-pointer items-center gap-3 py-1 pr-4 text-left ${focusRing}`}
                                    >
                                        <span className="min-w-0 truncate text-mute">
                                            {[
                                                ...(s.item
                                                    ? headings
                                                          .filter((name) => name !== 'key')
                                                          .map((name) => detail(schema, s.item!, name))
                                                    : []),
                                                `${s.items.length} ${s.items.length === 1 ? 'item' : 'items'}`,
                                                ...(sum !== null ? [`${sum} ${total!.label.toLowerCase()}`] : []),
                                            ]
                                                .filter(Boolean)
                                                .join(' · ')}
                                        </span>
                                        <ChevronRight
                                            size={14}
                                            aria-hidden="true"
                                            className={`flex-none text-mute transition-transform ${open ? 'rotate-90' : ''}`}
                                        />
                                    </button>
                                    {create && (s.drop || s.statuses) && holds(s.statuses, create.initial) && (
                                        <AddButton
                                            label={`${create.label} in ${s.label}`}
                                            onClick={() => onCreate(s.drop)}
                                        />
                                    )}
                                </div>
                            </td>
                        </tr>
                        {open && s.items.length === 0 && (
                            <tr className="border-b border-line">
                                <td colSpan={span} className="px-4 py-3 text-mute">
                                    No items.
                                </td>
                            </tr>
                        )}
                        {open &&
                            s.items.map((id) => {
                                const t = byId.get(id);
                                if (!t) return null;
                                return (
                                    <WorkItemNavItem
                                        key={t.id}
                                        value={String(t.id)}
                                        render={<tr />}
                                        draggable
                                        onDragStart={() => setDragging({ item: t, from: i })}
                                        onDragEnd={() => {
                                            setDragging(null);
                                            dragEnded = Date.now();
                                        }}
                                        onClick={() => justDragged() || router.visit(`${base}/items/${t.key}`)}
                                        onKeyDown={(e) => e.key === 'Enter' && router.visit(`${base}/items/${t.key}`)}
                                        className={`h-control cursor-pointer border-b border-line hover:bg-soft ${focusRing}`}
                                    >
                                        <td className="pr-6 pl-4 whitespace-nowrap text-mute">{t.key}</td>
                                        <td className="pr-4">{t.title}</td>
                                        {columns.map((n) => (
                                            <td key={n} className="pr-4 text-mute">
                                                {attribute(schema, t, n)}
                                            </td>
                                        ))}
                                    </WorkItemNavItem>
                                );
                            })}
                    </tbody>
                );
            })}
        </WorkItemNav>
    );
}

// Some browsers follow a drag with a click on the dragged card; it isn't one.
let dragEnded = 0;
const justDragged = () => Date.now() - dragEnded < 300;

// Shown while its heading is hovered or it has keyboard focus, so headings stay quiet.
function AddButton({ label, onClick }: { label: string; onClick: () => void }) {
    return (
        <button
            type="button"
            aria-label={label}
            title={label}
            onClick={onClick}
            className={`flex size-row flex-none cursor-pointer items-center justify-center text-mute opacity-0 group-hover:opacity-100 hover:bg-bg hover:text-fg focus-visible:opacity-100 ${focusRing}`}
        >
            <Plus size={14} aria-hidden="true" />
        </button>
    );
}

// Asks which way a dropped card goes when the cell allows more than one.
function DropDialog({
    choosing,
    onClose,
    schema,
    onChoose,
}: {
    choosing: { item: WorkItem; plan: Plan } | null;
    onClose: () => void;
    schema: Schema;
    onChoose: (way: Way | null) => void;
}) {
    const options = choosing ? choices(choosing.plan) : [];
    const label = (item: WorkItem, w: Way | null) =>
        w
            ? w.t.label || `Move to ${statusLabel(schema, item.type, w.to)}`
            : `Keep in ${statusLabel(schema, item.type, item.status)}`;
    const keydown = (e: React.KeyboardEvent<HTMLDivElement>) => {
        const n = Number(e.key);
        if (n >= 1 && n <= options.length) {
            e.preventDefault();
            onChoose(options[n - 1]);
            return;
        }
        if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
        e.preventDefault();
        const all = [...e.currentTarget.querySelectorAll<HTMLElement>('button')];
        const at = all.indexOf(document.activeElement as HTMLElement);
        all[(at + (e.key === 'ArrowDown' ? 1 : all.length - 1)) % all.length]?.focus();
    };
    return (
        <Modal
            open={choosing !== null}
            onOpenChange={(o) => !o && onClose()}
            title={choosing ? `Move ${choosing.item.key}` : ''}
        >
            {choosing && (
                <div className="flex flex-col gap-2" onKeyDown={keydown}>
                    {options.map((w, k) => (
                        <Button
                            key={w ? `${w.t.name}:${w.to}` : 'keep'}
                            hint={String(k + 1)}
                            data-autofocus={k === 0 ? true : undefined}
                            onClick={() => onChoose(w)}
                            className="w-full justify-between"
                        >
                            {label(choosing.item, w)}
                        </Button>
                    ))}
                </div>
            )}
        </Modal>
    );
}
