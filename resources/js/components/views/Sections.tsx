import { useCan } from '@/components/access';
import { ChevronRight } from 'lucide-react';
import { Link, router } from '@inertiajs/react';
import { Fragment, useState } from 'react';

import { IconColumn } from '@/components/Icon';
import { focusRing } from '@/components/ui/styles';
import { WorkItemNav, WorkItemNavItem } from '@/components/ui/work-item-nav';
import { WorkItemPreview } from '@/components/WorkItemLink';
import { Shown } from '@/components/attributes';

import type { Schema, WorkItem } from '@/types';

import {
    type Drop,
    type Way,
    type Plan,
    type Create,
    holds,
    type Section,
    detail,
    Attribute,
    ColumnName,
    Key,
    leads,
    Details,
    RowLink,
    openRow,
    endDrag,
    groupPage,
    justDragged,
    AddButton,
    columnHead,
    dropTarget,
    landing,
    landingLine,
    usePickUp,
    type Landing,
    type Place,
} from './shared';

// A row on the move, and the section it's from.
interface Moving {
    item: WorkItem;
    from: number;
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

export function SectionsView({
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
    ordered,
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
    /** Rows are in an order people give them, so a drop lands where it's dropped. */
    ordered: boolean;
}) {
    const canEdit = useCan('editor');
    const byId = new Map(items.map((t) => [t.id, t]));
    const [collapsed, toggle] = useCollapsed(storage);
    // Rows a section loaded past its first page, for the sections they were loaded on.
    const [more, setMore] = useState<{ sections: Section[]; rows: Record<number, number[]> }>({ sections, rows: {} });
    const extra = more.sections === sections ? more.rows : {};
    const [loading, setLoading] = useState<number | null>(null);
    const rowsIn = (i: number) => {
        const first = sections[i].items;
        const rest = (extra[i] ?? []).filter((id) => !first.includes(id) && byId.has(id));
        return [...first, ...rest];
    };
    const showMore = (i: number, after: number) => {
        setLoading(i);
        router.reload({
            only: ['items', 'section'],
            data: { section: i, after },
            preserveUrl: true,
            onSuccess: (page) => {
                const loaded = page.props.section as { section: number; items: number[] };
                setMore((prev) => {
                    const rows = prev.sections === sections ? prev.rows : {};
                    return {
                        sections,
                        rows: { ...rows, [loaded.section]: [...(rows[loaded.section] ?? []), ...loaded.items] },
                    };
                });
            },
            onFinish: () => setLoading(null),
        });
    };
    const [dragging, setDragging] = useState<Moving | null>(null);
    const [over, setOver] = useState<number | null>(null);
    const [land, setLand] = useState<Landing | null>(null);
    const columns = (show ?? []).filter((n) => n !== 'title' && n !== 'key');
    const lead = leads(schema, items);
    const span = columns.length + 2;
    const total = schema.fields.find((f) => f.kind === 'number' && show?.includes(f.name));
    const target = (to: number, moving: Moving | null): Plan | null => {
        if (!moving) return null;
        if (to === moving.from) return ordered ? { edit: {}, ways: [], keep: true } : null;
        const { item } = moving;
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
    const dropIn = (moving: Moving, to: number, at: Place | null) => {
        const plan = target(to, moving);
        if (!plan || (to === moving.from && !at)) return false;
        onDrop(moving.item, { ...plan, place: at });
        return true;
    };
    const pick = usePickUp<number>({
        enabled: canEdit,
        ordered,
        items,
        rows: (i) => (collapsed.has(sections[i].label) ? [] : rowsIn(i)),
        label: (i) => sections[i].label,
        accepts: (item, from, to) => target(to, { item, from }) !== null,
        beside: (i, step, axis) => (axis === 'y' && sections[i + step] ? i + step : null),
        drop: (item, from, to, at) => dropIn({ item, from }, to, at),
    });
    const moving = dragging ?? (pick.held && { item: pick.held.item, from: pick.held.home });
    const overSection = pick.held ? pick.held.group : over;
    const landed = pick.held ? pick.land : land;

    return (
        <WorkItemNav aria-label="Work Items" render={<table className="w-full border-collapse" />}>
            <thead>
                <tr className="h-control text-left">
                    <th className={`w-px pr-6 pl-4 whitespace-nowrap ${columnHead}`}>Key</th>
                    <th className={`pr-4 ${columnHead}`}>Title</th>
                    {columns.map((n) => (
                        <th key={n} className={`pr-6 whitespace-nowrap max-md:hidden ${columnHead}`}>
                            <ColumnName schema={schema} name={n} />
                        </th>
                    ))}
                </tr>
            </thead>
            {sections.map((s, i) => {
                const sum = total ? (s.sum ?? 0) : null;
                const plan = target(i, moving);
                const open = !collapsed.has(s.label);
                const rows = rowsIn(i);
                const left = s.count - rows.length;
                return (
                    <tbody
                        key={s.label}
                        onDragOver={(e) => {
                            if (!plan || !dragging) return;
                            e.preventDefault();
                            setOver(i);
                            if (ordered) setLand(landing(e, dragging.item.id));
                        }}
                        onDragLeave={(e) => {
                            if (e.currentTarget.contains(e.relatedTarget as Node | null)) return;
                            setOver(null);
                            setLand(null);
                        }}
                        onDrop={(e) => {
                            e.preventDefault();
                            const at = ordered ? (landing(e, dragging?.item.id ?? 0)?.place ?? null) : null;
                            setOver(null);
                            setLand(null);
                            if (dragging) dropIn(dragging, i, at);
                        }}
                        className={`transition-opacity ${overSection === i && moving?.from !== i ? dropTarget : ''} ${moving && !plan ? 'opacity-40' : ''}`}
                    >
                        <tr className="group border-b border-line bg-soft">
                            <td colSpan={span} className="p-0">
                                <div
                                    className={`flex min-h-control items-center gap-x-3 pr-2.25 pl-4 ${s.item ? 'max-md:flex-wrap max-md:pt-1' : ''}`}
                                >
                                    {sections.some((x) => x.icon) && (
                                        <IconColumn icon={s.icon} className="-mr-1 text-mute" />
                                    )}
                                    {s.item && headings.includes('key') && (
                                        <span className="whitespace-nowrap text-mute">{s.item.key}</span>
                                    )}
                                    {s.item ? (
                                        <WorkItemPreview
                                            item={s.item}
                                            render={<Link href={`${base}/items/${s.item.key}`} />}
                                            className={`font-semibold hover:text-accent-text hover:underline max-md:min-w-0 max-md:flex-1 ${focusRing}`}
                                        >
                                            {s.label}
                                        </WorkItemPreview>
                                    ) : (
                                        <span className="font-semibold">{s.label}</span>
                                    )}
                                    <button
                                        type="button"
                                        aria-expanded={open}
                                        aria-label={`${open ? 'Collapse' : 'Expand'} ${s.label}`}
                                        onClick={() => toggle(s.label)}
                                        className={`flex min-h-control min-w-0 flex-1 cursor-pointer items-center gap-3 py-1 pr-4 text-left ${s.item ? 'max-md:order-last max-md:basis-full' : ''} ${focusRing}`}
                                    >
                                        <span className="min-w-0 text-mute md:truncate">
                                            {s.item &&
                                                headings
                                                    .filter((name) => name !== 'key' && detail(schema, s.item!, name))
                                                    .map((name) => (
                                                        <Fragment key={name}>
                                                            <Shown
                                                                schema={schema}
                                                                item={s.item!}
                                                                name={name}
                                                                text={detail(schema, s.item!, name)}
                                                            />
                                                            {' · '}
                                                        </Fragment>
                                                    ))}
                                            {[
                                                `${s.count} ${s.count === 1 ? 'item' : 'items'}`,
                                                ...(sum !== null ? [`${sum} ${total!.label.toLowerCase()}`] : []),
                                            ].join(' · ')}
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
                        {open && s.count === 0 && (
                            <tr className="border-b border-line">
                                <td colSpan={span} className="px-4 py-3 text-mute">
                                    No items.
                                </td>
                            </tr>
                        )}
                        {open &&
                            rows.map((id) => {
                                const t = byId.get(id);
                                if (!t) return null;
                                return (
                                    <WorkItemNavItem
                                        key={t.id}
                                        value={String(t.id)}
                                        render={<tr />}
                                        draggable={canEdit}
                                        onDragStart={() => {
                                            pick.cancel();
                                            setDragging({ item: t, from: i });
                                        }}
                                        onDragEnd={() => {
                                            setDragging(null);
                                            setLand(null);
                                            endDrag();
                                        }}
                                        data-place={t.id}
                                        onClick={(e) => justDragged() || openRow(e, `${base}/items/${t.key}`)}
                                        onKeyDown={(e) => {
                                            pick.keyDown(e, t, i);
                                            if (e.key === 'Enter' && !e.defaultPrevented)
                                                router.visit(`${base}/items/${t.key}`);
                                        }}
                                        onBlur={pick.cancel}
                                        data-moving={pick.held?.item.id === t.id ? '' : undefined}
                                        className={`h-control scroll-mt-control cursor-pointer border-b border-line hover:bg-soft data-moving:bg-accent-soft ${landingLine(overSection === i ? landed : null, t.id, true)} ${focusRing}`}
                                    >
                                        <WorkItemPreview item={t} render={<td />} className="pr-6 pl-4">
                                            <Key schema={schema} item={t} lead={lead} />
                                        </WorkItemPreview>
                                        <WorkItemPreview
                                            item={t}
                                            render={<td />}
                                            className="pr-6 max-md:py-1 md:min-w-64"
                                        >
                                            <RowLink href={`${base}/items/${t.key}`}>{t.title}</RowLink>
                                            <Details schema={schema} item={t} columns={columns} />
                                        </WorkItemPreview>
                                        {columns.map((n) => (
                                            <td key={n} className="w-px pr-6 whitespace-nowrap text-mute max-md:hidden">
                                                <span className="block max-w-32 lg:max-w-56 truncate">
                                                    <Attribute schema={schema} item={t} name={n} base={base} />
                                                </span>
                                            </td>
                                        ))}
                                    </WorkItemNavItem>
                                );
                            })}
                        {open && left > 0 && (
                            <tr className="border-b border-line">
                                <td colSpan={span} className="p-0">
                                    <button
                                        type="button"
                                        disabled={loading === i}
                                        onClick={() => showMore(i, rows.length)}
                                        className={`flex h-control w-full cursor-pointer items-center px-4 text-left text-mute hover:bg-soft hover:text-fg disabled:cursor-default ${focusRing}`}
                                    >
                                        Show {Math.min(groupPage, left)} More
                                    </button>
                                </td>
                            </tr>
                        )}
                    </tbody>
                );
            })}
        </WorkItemNav>
    );
}
