import { Plus } from 'lucide-react';
import { Link, router } from '@inertiajs/react';
import { announce, keepFocus } from '@ui-sdk/core';
import { Fragment, useEffect, useRef, useState } from 'react';

import { isDated, refsOf, showValue } from '@/components/FieldInput';
import { IconColumn, Named } from '@/components/Icon';
import { fieldIcon, statusIcon, statusLabel, typeIcon, typeLabel } from '@/components/schema';

import { focusRing, heading } from '@/components/ui/styles';
import { WorkItemLink } from '@/components/WorkItemLink';

import type { Json, Schema, WorkItem, WorkItemRef, Transition, UserRef } from '@/types';

// What a drop sets besides status.
export interface Drop {
    fields?: Record<string, Json>;
    // Null takes the work item out of its parent.
    parent_id?: number | null;
    // The parent a declared column sets, to show it by.
    parent?: WorkItemRef;
    tags?: string[];
}

/** A drop's tags and parent, as a change to a work item sends them. */
export const attributesIn = ({ parent_id, tags }: Drop): Record<string, Json> => ({
    ...(tags && { tags }),
    ...(parent_id === undefined ? {} : parent_id === null ? { remove_parent: true } : { parent_id }),
});

export interface Group {
    label: string;
    icon?: string;
    statuses?: string[] | null;
    drop: Drop | null;
    user?: UserRef;
}

// A way into a status: the transition and the status it's taken to.
export interface Way {
    t: Transition;
    to: string;
}

// What dropping a card in a cell can do: set `edit`, and move through one of
// `ways`, or keep the card's status when `keep` is set; then put it at `place`
// in the view's order.
export interface Plan {
    edit: Drop;
    ways: Way[];
    keep: boolean;
    place?: Place | null;
}

/** Where a moved work item went: after a work item, or, at the top, before one. */
export type Place = { after: number } | { before: number };

/** Where a dragged work item would land among a group's rows, which carry `data-place` with their id. */
export interface Landing {
    // The row the line shows at, and on which edge of it.
    row: number;
    edge: 'top' | 'bottom';
    // Null when it lands where it already is.
    place: Place | null;
}

// landing reads where the pointer is among the rows of the group being dragged over.
export function landing(e: React.DragEvent<HTMLElement>, dragged: number): Landing | null {
    const rows = [...e.currentTarget.querySelectorAll<HTMLElement>('[data-place]')].map((el) => ({
        id: Number(el.dataset.place),
        middle: el.getBoundingClientRect().top + el.offsetHeight / 2,
    }));
    let at = rows.findIndex((r) => r.middle > e.clientY);
    if (at < 0) at = rows.length;
    return landingAt(
        rows.map((r) => r.id),
        at,
        dragged,
    );
}

// landingAt is the landing in the gap before rows[at], or after the last row. The dragged
// row stays in place while it moves: either edge of it means it doesn't move.
function landingAt(rows: number[], at: number, dragged: number): Landing | null {
    if (rows.length === 0) return null;
    const line =
        at < rows.length ? { row: rows[at], edge: 'top' as const } : { row: rows[at - 1], edge: 'bottom' as const };
    const from = rows.indexOf(dragged);
    if (from >= 0 && (at === from || at === from + 1)) return { ...line, place: null };
    const others = rows.filter((r) => r !== dragged);
    if (from >= 0 && at > from) at--;
    return { ...line, place: at > 0 ? { after: others[at - 1] } : { before: others[0] } };
}

// A work item picked up from the keyboard: the group it's in, and the group and
// position among that group's other work items where it would land.
interface Held<G> {
    item: WorkItem;
    home: G;
    group: G;
    at: number;
}

// usePickUp moves a work item between groups (a board's cells, a list's sections) from the
// keyboard: Space picks the focused one up, the arrows move where it would land, Space or
// Enter drops it there as a drag would, and Esc, Tab or a click elsewhere puts it back.
export function usePickUp<G extends string | number>({
    enabled,
    ordered,
    items,
    rows,
    label,
    accepts,
    beside,
    drop,
}: {
    enabled: boolean;
    // Whether a work item lands where it's put in a group, rather than just in it.
    ordered: boolean;
    items: WorkItem[];
    rows: (group: G) => number[];
    label: (group: G) => string;
    accepts: (item: WorkItem, home: G, group: G) => boolean;
    // The group a step along an axis from another, or null past the edge.
    beside: (group: G, step: -1 | 1, axis: 'x' | 'y') => G | null;
    // Drops a work item as a drag would, and says whether that does anything.
    drop: (item: WorkItem, home: G, group: G, place: Place | null) => boolean;
}) {
    const [held, setHeld] = useState<Held<G> | null>(null);
    // Blur reads it too, and a drop's dialog can take focus before the next render.
    const now = useRef<Held<G> | null>(null);
    const hold = (h: Held<G> | null) => {
        now.current = h;
        setHeld(h);
    };
    // A dropped work item renders anew in its new group once the server answers.
    const follow = useRef<number | null>(null);
    useEffect(() => {
        const id = follow.current;
        if (id === null) return;
        follow.current = null;
        keepFocus(() => document.querySelector<HTMLElement>(`[data-place="${id}"]`) ?? undefined);
    }, [items]);

    const others = (h: Held<G>, group = h.group) => rows(group).filter((id) => id !== h.item.id);
    const landed = (h: Held<G>) => {
        const all = rows(h.group);
        const from = all.indexOf(h.item.id);
        return landingAt(all, from >= 0 && h.at > from ? h.at + 1 : h.at, h.item.id);
    };
    const where = (h: Held<G>) =>
        ordered ? `${h.at + 1} of ${others(h).length + 1} in ${label(h.group)}` : `In ${label(h.group)}`;
    const name = (item: WorkItem) => `${item.key} ${item.title}`;
    const next = (h: Held<G>, step: -1 | 1, axis: 'x' | 'y') => {
        let g = beside(h.group, step, axis);
        while (g !== null && g !== h.home && !accepts(h.item, h.home, g)) g = beside(g, step, axis);
        return g;
    };
    const cancel = () => {
        const h = now.current;
        if (!h) return;
        hold(null);
        announce(`Put back ${name(h.item)}.`);
    };

    const keyDown = (e: React.KeyboardEvent, item: WorkItem, home: G) => {
        if (!enabled || e.altKey || e.ctrlKey || e.metaKey) return;
        const h = now.current;
        if (!h) {
            if (e.key !== ' ') return;
            e.preventDefault();
            const picked = { item, home, group: home, at: Math.max(0, rows(home).indexOf(item.id)) };
            hold(picked);
            announce(`Picked up ${name(item)}. ${where(picked)}.`);
            return;
        }
        let moved: Held<G> | null = null;
        switch (e.key) {
            case ' ':
            case 'Enter': {
                hold(null);
                const done = drop(h.item, h.home, h.group, ordered ? (landed(h)?.place ?? null) : null);
                if (done) follow.current = h.item.id;
                announce(done ? `Dropped ${name(h.item)}. ${where(h)}.` : `Put back ${name(h.item)}.`);
                break;
            }
            case 'Escape':
                cancel();
                break;
            case 'ArrowUp':
            case 'ArrowDown': {
                const step = e.key === 'ArrowUp' ? -1 : 1;
                const at = h.at + step;
                if (ordered && at >= 0 && at <= others(h).length) moved = { ...h, at };
                else {
                    const g = next(h, step, 'y');
                    if (g !== null) moved = { ...h, group: g, at: step < 0 ? others(h, g).length : 0 };
                }
                break;
            }
            case 'ArrowLeft':
            case 'ArrowRight': {
                const g = next(h, e.key === 'ArrowLeft' ? -1 : 1, 'x');
                if (g !== null) moved = { ...h, group: g, at: Math.min(h.at, others(h, g).length) };
                break;
            }
            default:
                return;
        }
        // The view's own keys (single-letter shortcuts, focus moves) wait until it's dropped.
        e.preventDefault();
        e.stopPropagation();
        if (moved) {
            hold(moved);
            announce(`${where(moved)}.`);
        }
    };

    return { held, land: held && ordered ? landed(held) : null, keyDown, cancel };
}

// A column's name, in view while its rows scroll. The line is drawn here, since
// a collapsed table's own borders scroll away.
export const columnHead = `sticky top-0 z-20 bg-bg after:absolute after:inset-x-0 after:bottom-0 after:h-px after:bg-line ${heading}`;

// A group a drag can drop in, while it's over it: an outline, so the group doesn't change size.
export const dropTarget = 'outline-2 outline-solid outline-accent -outline-offset-2';

// The line a landing shows on its row. Firefox lays out a table row's ::before as one more
// cell, so a table row draws it on each of its cells instead.
export function landingLine(l: Landing | null, id: number, cells = false): string {
    if (l?.row !== id) return '';
    if (cells)
        return l.edge === 'top'
            ? '*:relative *:before:absolute *:before:inset-x-0 *:before:h-0.5 *:before:bg-accent *:before:-top-px'
            : '*:relative *:before:absolute *:before:inset-x-0 *:before:h-0.5 *:before:bg-accent *:before:-bottom-px';
    return l.edge === 'top'
        ? 'relative before:absolute before:inset-x-0 before:h-0.5 before:bg-accent before:-top-px'
        : 'relative before:absolute before:inset-x-0 before:h-0.5 before:bg-accent before:-bottom-px';
}

// A drop's choices, in order: keeping the status (null), then each way.
export const choices = (plan: Plan): (Way | null)[] => [...(plan.keep ? [null] : []), ...plan.ways];

// A board cell: the ids of its first cards, and how many it holds.
export interface Cell {
    items: number[];
    count: number;
}

export interface Board {
    columns: Group[];
    lanes: Group[];
    swimlanes: boolean;
    cells: Cell[][];
}

// How many of a list's rows the page holds, of how many.
export interface Paging {
    rows: number;
    total: number;
}

// How many more work items a board cell or a section loads at a time, as the server sends them.
export const groupPage = 50;

// Creating in a place (a section, a board cell): the view's first new button,
// for places that hold its type's first status.
export interface Create {
    label: string;
    initial: string;
}

export const holds = (statuses: string[] | null | undefined, status: string) => !statuses || statuses.includes(status);

// A list's section: the ids of its first page of work items, in the view's order,
// how many it holds in all and their sum of the view's first number field, and
// the work item it stands for when the list is split by parent or a work item field.
export interface Section extends Group {
    item?: WorkItem;
    items: number[];
    count: number;
    sum?: number;
}

// A section heading's detail: dates read with their field's label ("Ends
// Dec 10, 2026"), since a bare date doesn't say which one it is.
export function detail(schema: Schema, item: WorkItem, name: string): string {
    const v = attribute(schema, item, name);
    const field = schema.fields.find((f) => f.name === name);
    return v && field && isDated(field, item.fields[name]) ? `${field.label} ${v}` : v;
}

export function attribute(schema: Schema, item: WorkItem, name: string): string {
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

/** An attribute as text, or as `text`, with its value's icon when it's a status or an option that has one. */
export function Shown({
    schema,
    item,
    name,
    text = attribute(schema, item, name),
}: {
    schema: Schema;
    item: WorkItem;
    name: string;
    text?: string;
}) {
    const field = schema.fields.find((f) => f.name === name);
    const icon =
        name === 'status'
            ? statusIcon(schema, item.type, item.status)
            : field?.options.find((o) => o.name === item.fields[name])?.icon;
    return <Named icon={icon}>{text}</Named>;
}

/** Whether a list keeps a column for its work items' type icons: one of them has one. */
export const leads = (schema: Schema, items: WorkItem[]) => items.some((t) => typeIcon(schema, t.type));

/** A work item's key in a list, after its type's icon when the list has a column for them. */
export function Key({ schema, item, lead }: { schema: Schema; item: WorkItem; lead: boolean }) {
    return (
        <span className="flex items-center gap-2 whitespace-nowrap text-mute">
            {lead && <IconColumn icon={typeIcon(schema, item.type)} />}
            {item.key}
        </span>
    );
}

/** An attribute in a table's cell: the work items it holds open, and the rest is text. */
export function Attribute({
    schema,
    item,
    name,
    base,
}: {
    schema: Schema;
    item: WorkItem;
    name: string;
    base: string;
}) {
    const field = schema.fields.find((f) => f.name === name);
    const refs =
        name === 'parent' && !field
            ? refsOf(item.parent)
            : field?.kind === 'work_item'
              ? refsOf(item.fields[name])
              : [];
    if (refs.length === 0) return <Shown schema={schema} item={item} name={name} />;
    return refs.map((r, i) => (
        <Fragment key={r.id}>
            {i > 0 && ', '}
            <WorkItemLink
                item={r}
                base={base}
                tabIndex={-1}
                draggable={false}
                className="underline decoration-line-strong underline-offset-4 hover:text-fg"
            />
        </Fragment>
    ));
}

/** What a work item holds of these, as one line. */
export function Values({ schema, item, names }: { schema: Schema; item: WorkItem; names: string[] }) {
    return names
        .filter((n) => attribute(schema, item, n))
        .map((n, i) => (
            <Fragment key={n}>
                {i > 0 && ' · '}
                <Shown schema={schema} item={item} name={n} />
            </Fragment>
        ));
}

// A row's secondary columns as one muted line, which stands in for them below `md`.
export function Details({ schema, item, columns }: { schema: Schema; item: WorkItem; columns: string[] }) {
    return (
        <span className="block text-meta text-mute empty:hidden md:hidden">
            <Values schema={schema} item={item} names={columns} />
        </span>
    );
}

/** A column's name, with its icon. */
export function ColumnName({ schema, name }: { schema: Schema; name: string }) {
    return <Named icon={fieldIcon(schema, name)}>{labelOf(schema, name)}</Named>;
}

function labelOf(schema: Schema, name: string): string {
    const f = schema.fields.find((x) => x.name === name);
    if (f) return f.label;
    return name.replace(/_/g, ' ').replace(/^./, (c) => c.toUpperCase());
}

// A row opens its work item on a click anywhere; its title is also a link, for a
// new tab or a middle click, which opens it on its own. Dragging it drags the row.
export function RowLink({ href, children }: { href: string; children: React.ReactNode }) {
    return (
        <Link href={href} tabIndex={-1} draggable={false}>
            {children}
        </Link>
    );
}

export function openRow(e: React.MouseEvent, href: string) {
    if ((e.target as Element).closest('a')) return;
    router.visit(href);
}

// Some browsers follow a drag with a click on the dragged card; it isn't one.
let dragEnded = 0;
export const endDrag = () => {
    dragEnded = Date.now();
};
export const justDragged = () => Date.now() - dragEnded < 300;

// Shown while its heading is hovered or it has keyboard focus, so headings stay
// quiet; always below `md`, where a touch can't hover.
export function AddButton({ label, onClick }: { label: string; onClick: () => void }) {
    return (
        <button
            type="button"
            aria-label={label}
            title={label}
            onClick={onClick}
            className={`flex size-row flex-none cursor-pointer items-center justify-center text-mute opacity-0 group-hover:opacity-100 hover:bg-bg max-md:opacity-100 hover:text-fg focus-visible:opacity-100 ${focusRing}`}
        >
            <Plus size={14} aria-hidden="true" />
        </button>
    );
}
