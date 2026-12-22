import { Plus } from 'lucide-react';
import { Link, router } from '@inertiajs/react';

import { showValue } from '@/components/FieldInput';
import { statusLabel, typeLabel } from '@/components/schema';

import { focusRing } from '@/components/ui/styles';

import type { Json, Schema, WorkItem, Transition, UserRef } from '@/types';

// What a drop sets besides status.
export interface Drop {
    fields?: Record<string, Json>;
    parent_id?: number;
}

export interface Group {
    label: string;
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
    const all = [...e.currentTarget.querySelectorAll<HTMLElement>('[data-place]')].map((el) => ({
        id: Number(el.dataset.place),
        middle: el.getBoundingClientRect().top + el.offsetHeight / 2,
    }));
    const from = all.findIndex((r) => r.id === dragged);
    const rows = all.filter((r) => r.id !== dragged);
    if (rows.length === 0) return null;
    let at = rows.findIndex((r) => r.middle > e.clientY);
    if (at < 0) at = rows.length;
    const line =
        at < rows.length
            ? { row: rows[at].id, edge: 'top' as const }
            : { row: rows[at - 1].id, edge: 'bottom' as const };
    const place = at === from ? null : at > 0 ? { after: rows[at - 1].id } : { before: rows[0].id };
    return { ...line, place };
}

// stepKey moves a work item a place within its group on Alt+Up or Alt+Down: the
// place to put it, or null when the key isn't one or it's already at that end.
export function stepKey(e: React.KeyboardEvent, ids: number[], id: number): Place | null {
    if (!e.altKey || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return null;
    e.preventDefault();
    const i = ids.indexOf(id);
    if (e.key === 'ArrowUp') return i > 0 ? { before: ids[i - 1] } : null;
    return i >= 0 && i < ids.length - 1 ? { after: ids[i + 1] } : null;
}

// The line a landing shows on its row.
export const landingLine = (l: Landing | null, id: number) =>
    l?.row === id
        ? `relative before:absolute before:inset-x-0 before:h-0.5 before:bg-accent ${l.edge === 'top' ? 'before:-top-px' : 'before:-bottom-px'}`
        : '';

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
    return v && field?.kind === 'date' ? `${field.label} ${v}` : v;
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

// A row's secondary columns as one muted line, which stands in for them below `md`.
export function Details({ schema, item, columns }: { schema: Schema; item: WorkItem; columns: string[] }) {
    const text = columns
        .map((n) => attribute(schema, item, n))
        .filter(Boolean)
        .join(' · ');
    return text ? <span className="block text-meta text-mute md:hidden">{text}</span> : null;
}

export function labelOf(schema: Schema, name: string): string {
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
