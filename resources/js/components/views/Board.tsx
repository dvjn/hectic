import { useCan } from '@/components/access';
import { ChevronRight } from 'lucide-react';
import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { statusLabel, typeLabel } from '@/components/schema';

import { focusRing } from '@/components/ui/styles';
import { WorkItemNav, WorkItemNavItem } from '@/components/ui/work-item-nav';

import { Button } from '@/components/ui/button';
import { Modal } from '@/components/ui/dialog';

import type { Schema, WorkItem } from '@/types';

import {
    type Drop,
    type Way,
    type Plan,
    choices,
    type Board,
    type Create,
    holds,
    attribute,
    endDrag,
    justDragged,
    AddButton,
    groupPage,
    landing,
    landingLine,
    stepKey,
    type Landing,
    type Place,
} from './shared';

export function BoardView({
    schema,
    items,
    board,
    show,
    base,
    waysInto,
    onDrop,
    onPlace,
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
    /** Moves a work item a place within its group, from the keyboard; set where people order them. */
    onPlace?: (item: WorkItem, place: Place) => void;
    create: Create | null;
    onCreate: (at: Drop | null) => void;
}) {
    const canEdit = useCan('editor');
    const byId = new Map(items.map((t) => [t.id, t]));
    const [dragging, setDragging] = useState<{ item: WorkItem; lane: number; column: number } | null>(null);
    const [over, setOver] = useState<string | null>(null);
    const [land, setLand] = useState<Landing | null>(null);
    const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
    const toggle = (label: string) =>
        setCollapsed((prev) => {
            const next = new Set(prev);
            if (next.has(label)) next.delete(label);
            else next.add(label);
            return next;
        });
    // Cards a cell loaded past its first page, for the board they were loaded on.
    const [more, setMore] = useState<{ board: Board; cells: Record<string, number[]> }>({ board, cells: {} });
    const extra = more.board === board ? more.cells : {};
    const [loading, setLoading] = useState<string | null>(null);
    const cardsIn = (i: number, j: number) => {
        const first = board.cells[i][j].items;
        const rest = (extra[`${i}:${j}`] ?? []).filter((id) => !first.includes(id) && byId.has(id));
        return [...first, ...rest];
    };
    const showMore = (i: number, j: number, after: number) => {
        setLoading(`${i}:${j}`);
        router.reload({
            only: ['items', 'cell'],
            data: { lane: i, column: j, after },
            preserveUrl: true,
            onSuccess: (page) => {
                const cell = page.props.cell as { lane: number; column: number; items: number[] };
                const key = `${cell.lane}:${cell.column}`;
                setMore((prev) => {
                    const cells = prev.board === board ? prev.cells : {};
                    return { board, cells: { ...cells, [key]: [...(cells[key] ?? []), ...cell.items] } };
                });
            },
            onFinish: () => setLoading(null),
        });
    };
    const counts = board.columns.map((_, j) => board.cells.reduce((n, lane) => n + lane[j].count, 0));
    // The last column closes with a line just outside it, which the board clips
    // when the columns reach its edge, so it shows only beside spare space.
    const edge = 'last:border-r-0 last:shadow-edge';
    // Below `md` a column is one fixed width, and the page snaps to it as it scrolls sideways.
    const grid = { '--columns': board.columns.length } as React.CSSProperties;
    const gridClass =
        'grid grid-cols-[repeat(var(--columns),minmax(14rem,24rem))] max-md:grid-cols-[repeat(var(--columns),17rem)]';

    // What dropping the dragged card in a cell can do, or null if it can't go there.
    const target = (lane: number, column: number): Plan | null => {
        if (!dragging) return null;
        const { item } = dragging;
        if (lane === dragging.lane && column === dragging.column) return { edit: {}, ways: [], keep: true };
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
                className={`sticky top-0 z-10 ${gridClass} bg-bg before:absolute before:inset-x-0 before:bottom-full before:h-screen before:bg-bg after:absolute after:inset-x-0 after:bottom-0 after:h-px after:bg-line`}
                style={grid}
            >
                {board.columns.map((c, j) => (
                    <header
                        key={c.label}
                        className={`group flex h-control snap-start items-center gap-2 border-r border-b border-line pr-1 pl-4 ${edge}`}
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
                <div key={`${lane.label}:${JSON.stringify(lane.drop)}`} className="border-b border-line">
                    {board.swimlanes && (
                        <div className="group sticky left-0 flex h-control items-center border-b border-line bg-soft pr-1">
                            <button
                                type="button"
                                aria-expanded={!collapsed.has(lane.label)}
                                onClick={() => toggle(lane.label)}
                                className={`flex h-control flex-1 cursor-pointer items-center gap-2 px-4 text-left ${focusRing}`}
                            >
                                <span className="font-semibold">{lane.label}</span>
                                <span className="text-mute">{board.cells[i].reduce((n, c) => n + c.count, 0)}</span>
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
                    <div className={`-mb-px ${gridClass}`} style={grid} hidden={collapsed.has(lane.label)}>
                        {board.columns.map((_, j) => {
                            const id = `${i}:${j}`;
                            const d = target(i, j);
                            const cards = cardsIn(i, j);
                            const left = board.cells[i][j].count - cards.length;
                            return (
                                <section
                                    key={j}
                                    onDragOver={(e) => {
                                        if (!d || !dragging) return;
                                        e.preventDefault();
                                        setOver(id);
                                        setLand(landing(e, dragging.item.id));
                                    }}
                                    onDragLeave={(e) => {
                                        if (e.currentTarget.contains(e.relatedTarget as Node | null)) return;
                                        setOver(null);
                                        setLand(null);
                                    }}
                                    onDrop={(e) => {
                                        e.preventDefault();
                                        const at = landing(e, dragging?.item.id ?? 0)?.place ?? null;
                                        setOver(null);
                                        setLand(null);
                                        if (!dragging || !d) return;
                                        const home = dragging.lane === i && dragging.column === j;
                                        if (!home || at) onDrop(dragging.item, { ...d, place: at });
                                    }}
                                    className={`relative min-h-16 border-r border-line transition-opacity ${edge} ${over === id && !(dragging?.lane === i && dragging.column === j) ? 'bg-accent-soft' : ''} ${dragging && !d ? 'opacity-40' : ''}`}
                                >
                                    {cards.map((workItemId) => {
                                        const t = byId.get(workItemId);
                                        if (!t) return null;
                                        return (
                                            <WorkItemNavItem
                                                key={t.id}
                                                value={String(t.id)}
                                                render={<Link href={`${base}/items/${t.key}`} />}
                                                draggable={canEdit}
                                                onClick={(e) => justDragged() && e.preventDefault()}
                                                onKeyDown={(e) => {
                                                    const at = onPlace && stepKey(e, cards, t.id);
                                                    if (at) onPlace(t, at);
                                                }}
                                                onDragStart={() => setDragging({ item: t, lane: i, column: j })}
                                                onDragEnd={() => {
                                                    setDragging(null);
                                                    setLand(null);
                                                    endDrag();
                                                }}
                                                data-place={t.id}
                                                className={`flex w-full cursor-pointer flex-col gap-1 border-b border-line px-4 py-2.5 text-left hover:bg-soft ${landingLine(over === id ? land : null, t.id)} ${focusRing}`}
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
                                    {left > 0 && (
                                        <button
                                            type="button"
                                            disabled={loading === id}
                                            onClick={() => showMore(i, j, cards.length)}
                                            className={`flex h-row w-full cursor-pointer items-center px-4 text-left text-mute hover:bg-soft hover:text-fg disabled:cursor-default ${focusRing}`}
                                        >
                                            Show {Math.min(groupPage, left)} More
                                        </button>
                                    )}
                                </section>
                            );
                        })}
                    </div>
                </div>
            ))}
        </WorkItemNav>
    );
}

export // Asks which way a dropped card goes when the cell allows more than one.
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
