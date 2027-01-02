import { useCan } from '@/components/access';
import { ChevronRight } from 'lucide-react';
import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { attribute, Shown } from '@/components/attributes';
import { CardBody } from '@/components/CardBody';
import { Icon, IconColumn, Named } from '@/components/Icon';
import { statusIcon, statusLabel, typeIcon, typeLabel } from '@/components/schema';

import { focusRing } from '@/components/ui/styles';
import { WorkItemNav, WorkItemNavItem } from '@/components/ui/work-item-nav';

import { Button } from '@/components/ui/button';
import { Modal } from '@/components/ui/dialog';
import { WorkItemPreview } from '@/components/WorkItemLink';

import type { CardLine, Schema, WorkItem } from '@/types';

import {
    type Drop,
    type Way,
    type Plan,
    choices,
    type Board,
    type Create,
    holds,
    endDrag,
    justDragged,
    AddButton,
    groupPage,
    dropTarget,
    landing,
    landingLine,
    usePickUp,
    type Landing,
    type Place,
} from './shared';

// A card on the move, and the cell it's from, as `lane:column`.
interface Moving {
    item: WorkItem;
    cell: string;
}

const cellOf = (cell: string) => cell.split(':').map(Number);

export function BoardView({
    schema,
    items,
    board,
    show,
    card,
    previews,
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
    // What the config says a card shows; empty for the key, type, title and `show`.
    card: CardLine[];
    // Whether hovering a card previews its work item.
    previews: boolean;
    base: string;
    waysInto: (item: WorkItem, statuses: string[]) => Way[];
    onDrop: (item: WorkItem, plan: Plan) => void;
    create: Create | null;
    onCreate: (at: Drop | null) => void;
}) {
    const canEdit = useCan('editor');
    const byId = new Map(items.map((t) => [t.id, t]));
    const [dragging, setDragging] = useState<Moving | null>(null);
    const [over, setOver] = useState<string | null>(null);
    const [land, setLand] = useState<Landing | null>(null);
    const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
    const isOpen = (i: number) => !collapsed.has(board.lanes[i].label);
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
    // Below `md` a column is one fixed width, and the page snaps to it as it scrolls sideways.
    const grid = { '--columns': board.columns.length } as React.CSSProperties;
    const gridClass =
        'grid grid-cols-[repeat(var(--columns),minmax(14rem,1fr))] max-md:grid-cols-[repeat(var(--columns),17rem)]';

    // What dropping a moving card in a cell can do, or null if it can't go there.
    const target = (cell: string, moving: Moving | null): Plan | null => {
        if (!moving) return null;
        const { item } = moving;
        const [lane, column] = cellOf(cell);
        const [fromLane, fromColumn] = cellOf(moving.cell);
        const col = board.columns[column];
        const row = board.lanes[lane];
        const edit: Drop = {};
        if (column !== fromColumn && col.drop) Object.assign(edit, col.drop);
        if (lane !== fromLane && row.drop) {
            edit.fields = { ...edit.fields, ...row.drop.fields };
            if (row.drop.parent_id !== undefined) edit.parent_id = row.drop.parent_id;
            if (row.drop.tags) edit.tags = row.drop.tags;
        }
        // The statuses the card may end in: the column's, narrowed by the lane's
        // when the card changes lane.
        let statuses = col.statuses;
        if (lane !== fromLane && row.statuses) {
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
    const dropIn = (moving: Moving, cell: string, at: Place | null) => {
        const plan = target(cell, moving);
        // In its own cell it may only change place, or take another of the column's statuses.
        if (!plan || (cell === moving.cell && !at && !plan.ways.length)) return false;
        onDrop(moving.item, { ...plan, place: at });
        return true;
    };
    const pick = usePickUp<string>({
        enabled: canEdit,
        ordered: true,
        items,
        rows: (cell) => {
            const [i, j] = cellOf(cell);
            return isOpen(i) ? cardsIn(i, j) : [];
        },
        label: (cell) => {
            const [i, j] = cellOf(cell);
            return board.swimlanes ? `${board.columns[j].label}, ${board.lanes[i].label}` : board.columns[j].label;
        },
        accepts: (item, home, cell) => target(cell, { item, cell: home }) !== null,
        beside: (cell, step, axis) => {
            const [i, j] = cellOf(cell);
            return axis === 'x' && board.columns[j + step] ? `${i}:${j + step}` : null;
        },
        drop: (item, home, cell, at) => dropIn({ item, cell: home }, cell, at),
    });
    const moving = dragging ?? (pick.held && { item: pick.held.item, cell: pick.held.home });
    const overCell = pick.held ? pick.held.group : over;
    const landed = pick.held ? pick.land : land;

    const dropZone = (id: string) => ({
        onDragOver: (e: React.DragEvent<HTMLElement>) => {
            if (!dragging || !target(id, dragging)) return;
            e.preventDefault();
            setOver(id);
            setLand(landing(e, dragging.item.id));
        },
        onDragLeave: (e: React.DragEvent<HTMLElement>) => {
            if (e.currentTarget.contains(e.relatedTarget as Node | null)) return;
            setOver(null);
            setLand(null);
        },
        onDrop: (e: React.DragEvent<HTMLElement>) => {
            e.preventDefault();
            const at = landing(e, dragging?.item.id ?? 0)?.place ?? null;
            setOver(null);
            setLand(null);
            if (dragging) dropIn(dragging, id, at);
        },
    });
    const zoneClass = (id: string) =>
        `${overCell === id && moving?.cell !== id ? dropTarget : ''} ${moving && !target(id, moving) ? 'opacity-40' : ''}`;

    const creatable = (i: number, j: number) =>
        !!create && holds(board.columns[j].statuses, create.initial) && holds(board.lanes[i].statuses, create.initial);
    const laneColumn = (i: number) => board.columns.findIndex((_, j) => creatable(i, j));
    const createIn = (i: number, j: number) =>
        onCreate({
            fields: { ...board.columns[j].drop?.fields, ...board.lanes[i].drop?.fields },
            parent_id: board.lanes[i].drop?.parent_id ?? board.columns[j].drop?.parent_id,
            tags: board.lanes[i].drop?.tags ?? board.columns[j].drop?.tags,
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
                        className={`group flex h-control snap-start items-center gap-2 border-r border-b border-line pr-2.25 pl-4 last:border-r-0`}
                    >
                        <Icon icon={c.icon} className="text-mute" />
                        <span className="font-semibold">{c.label}</span>
                        <span className="flex-1 text-mute">{counts[j]}</span>
                        {!board.swimlanes && creatable(0, j) && (
                            <AddButton label={`${create!.label} in ${c.label}`} onClick={() => createIn(0, j)} />
                        )}
                    </header>
                ))}
            </div>
            {board.lanes.map((lane, i) => (
                <div
                    key={`${lane.label}:${JSON.stringify(lane.drop)}`}
                    className={isOpen(i) ? 'border-b border-line' : ''}
                >
                    {board.swimlanes && (
                        <div className="group sticky left-0 flex h-control items-center border-b border-line bg-soft pr-1">
                            <button
                                type="button"
                                aria-expanded={isOpen(i)}
                                onClick={() => toggle(lane.label)}
                                className={`flex h-control flex-1 cursor-pointer items-center gap-2 px-4 text-left ${focusRing}`}
                            >
                                {board.lanes.some((l) => l.icon) && <IconColumn icon={lane.icon} />}
                                <span className="font-semibold">{lane.label}</span>
                                <span className="text-mute">{board.cells[i].reduce((n, c) => n + c.count, 0)}</span>
                                <ChevronRight
                                    size={14}
                                    aria-hidden="true"
                                    className={`text-mute transition-transform ${isOpen(i) ? 'rotate-90' : ''}`}
                                />
                            </button>
                            {laneColumn(i) !== -1 && (
                                <AddButton
                                    label={`${create!.label} in ${lane.label}`}
                                    onClick={() => createIn(i, laneColumn(i))}
                                />
                            )}
                            {/* A closed lane takes a card on its heading, under each column. */}
                            {dragging && !isOpen(i) && (
                                <div className={`absolute inset-0 ${gridClass}`} style={grid}>
                                    {board.columns.map((c, j) => (
                                        <div
                                            key={c.label}
                                            {...dropZone(`${i}:${j}`)}
                                            className={zoneClass(`${i}:${j}`)}
                                        />
                                    ))}
                                </div>
                            )}
                        </div>
                    )}
                    <div className={`-mb-px ${gridClass}`} style={grid} hidden={!isOpen(i)}>
                        {board.columns.map((_, j) => {
                            const id = `${i}:${j}`;
                            const cards = cardsIn(i, j);
                            const left = board.cells[i][j].count - cards.length;
                            return (
                                <section
                                    key={j}
                                    {...dropZone(id)}
                                    className={`relative min-h-12 border-r border-line transition-opacity last:border-r-0 ${zoneClass(id)}`}
                                >
                                    {cards.map((workItemId) => {
                                        const t = byId.get(workItemId);
                                        if (!t) return null;
                                        const link = <Link href={`${base}/items/${t.key}`} />;
                                        return (
                                            <WorkItemNavItem
                                                key={t.id}
                                                value={String(t.id)}
                                                render={previews ? <WorkItemPreview item={t} render={link} /> : link}
                                                draggable={canEdit}
                                                onClick={(e) => justDragged() && e.preventDefault()}
                                                onKeyDown={(e) => pick.keyDown(e, t, id)}
                                                onBlur={pick.cancel}
                                                onDragStart={() => {
                                                    pick.cancel();
                                                    setDragging({ item: t, cell: id });
                                                }}
                                                onDragEnd={() => {
                                                    setDragging(null);
                                                    setLand(null);
                                                    endDrag();
                                                }}
                                                data-place={t.id}
                                                data-moving={pick.held?.item.id === t.id ? '' : undefined}
                                                className={`flex w-full cursor-pointer flex-col gap-1 border-b border-line px-4 py-2.5 text-left hover:bg-soft data-moving:bg-accent-soft ${landingLine(overCell === id ? landed : null, t.id)} ${focusRing}`}
                                            >
                                                {card.length ? (
                                                    <CardBody
                                                        schema={schema}
                                                        item={t}
                                                        card={card}
                                                        says={[...(board.columns[j].says ?? []), ...(lane.says ?? [])]}
                                                    />
                                                ) : (
                                                    <>
                                                        <span className="text-meta text-mute">
                                                            {t.key}
                                                            {' · '}
                                                            <Named icon={typeIcon(schema, t.type)}>
                                                                {typeLabel(schema, t.type)}
                                                            </Named>
                                                        </span>
                                                        <span className="leading-snug wrap-anywhere">{t.title}</span>
                                                        {show && show.length > 0 && (
                                                            <span className="flex flex-wrap gap-x-3 text-meta text-mute">
                                                                {show
                                                                    .filter((name) => attribute(schema, t, name))
                                                                    .map((name) => (
                                                                        <span key={name}>
                                                                            <Shown
                                                                                schema={schema}
                                                                                item={t}
                                                                                name={name}
                                                                            />
                                                                        </span>
                                                                    ))}
                                                            </span>
                                                        )}
                                                    </>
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
    const icon = (item: WorkItem, w: Way | null) =>
        w?.t.label ? w.t.icon : statusIcon(schema, item.type, w ? w.to : item.status);
    const lead = !!choosing && options.some((w) => icon(choosing.item, w));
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
                            {lead && <IconColumn icon={icon(choosing.item, w)} />}
                            {label(choosing.item, w)}
                        </Button>
                    ))}
                </div>
            )}
        </Modal>
    );
}
