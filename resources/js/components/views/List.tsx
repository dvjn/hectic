import { router } from '@inertiajs/react';

import { useEffect, useState, type KeyboardEvent, type MouseEvent } from 'react';

import { focusRing } from '@/components/ui/styles';
import { WorkItemNav, WorkItemNavItem, WorkItemOrder, WorkItemOrderItem } from '@/components/ui/work-item-nav';
import { WorkItemPreview } from '@/components/WorkItemLink';

import type { Schema, WorkItem } from '@/types';

import { Attribute, columnHead, ColumnName, Details, Key, leads, RowLink, openRow, type Place } from './shared';

export function ListView({
    schema,
    items,
    show,
    base,
    onMove,
}: {
    schema: Schema;
    items: WorkItem[];
    show: string[] | null;
    base: string;
    /** Lets people put the rows in order. */
    onMove?: (item: WorkItem, place: Place) => void;
}) {
    const columns = (show ?? []).filter((n) => n !== 'title' && n !== 'key');
    const lead = leads(schema, items);
    const ids = items.map((t) => String(t.id));
    // The order on screen runs ahead of the server's until its answer arrives.
    const [order, setOrder] = useState(ids);
    const idsKey = ids.join(',');
    useEffect(() => setOrder(idsKey ? idsKey.split(',') : []), [idsKey]);
    const byId = new Map(items.map((t) => [String(t.id), t]));

    const reorder = (next: string[]) => {
        const moved = movedIn(order, next);
        setOrder(next);
        if (!moved) return;
        const i = next.indexOf(moved);
        onMove!(byId.get(moved)!, i > 0 ? { after: Number(next[i - 1]) } : { before: Number(next[1]) });
    };

    const rowProps = (t: WorkItem) => ({
        key: t.id,
        value: String(t.id),
        'data-place': t.id,
        render: <tr />,
        onClick: (e: MouseEvent<HTMLElement>) => openRow(e, `${base}/items/${t.key}`),
        onKeyDown: (e: KeyboardEvent<HTMLElement>) =>
            e.key === 'Enter' && !e.defaultPrevented && router.visit(`${base}/items/${t.key}`),
        className: `h-control scroll-mt-control cursor-pointer border-b border-line hover:bg-soft ${onMove ? 'select-none' : ''} data-dragging:relative data-dragging:z-10 data-dragging:bg-bg data-dragging:shadow-md data-dragging:[translate:var(--drag-x,0)_var(--drag-y,0)] data-moving:bg-accent-soft ${focusRing}`,
    });
    const cells = (t: WorkItem) => (
        <>
            <WorkItemPreview item={t} render={<td />} className="pr-6 pl-4">
                <Key schema={schema} item={t} lead={lead} />
            </WorkItemPreview>
            <WorkItemPreview item={t} render={<td />} className="pr-6 max-md:py-1 md:min-w-64">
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
        </>
    );

    return (
        <table className="w-full border-collapse">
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
            {onMove ? (
                <WorkItemOrder aria-label="Work Items" render={<tbody />} value={order} onValueChange={reorder}>
                    {(state) => (
                        <>
                            {state.order.flatMap((id) => {
                                const t = byId.get(id);
                                if (!t) return [];
                                const { key, ...props } = rowProps(t);
                                return [
                                    <WorkItemOrderItem key={key} {...props}>
                                        {cells(t)}
                                    </WorkItemOrderItem>,
                                ];
                            })}
                        </>
                    )}
                </WorkItemOrder>
            ) : (
                <WorkItemNav aria-label="Work Items" render={<tbody />}>
                    {items.map((t) => {
                        const { key, ...props } = rowProps(t);
                        return (
                            <WorkItemNavItem key={key} {...props}>
                                {cells(t)}
                            </WorkItemNavItem>
                        );
                    })}
                </WorkItemNav>
            )}
        </table>
    );
}

// movedIn is the one key that moved between two orders of the same keys, or null if none did.
function movedIn(before: string[], after: string[]): string | null {
    const i = before.findIndex((k, j) => k !== after[j]);
    if (i < 0) return null;
    const without = (list: string[], k: string) => list.filter((x) => x !== k).join(',');
    return without(before, after[i]) === without(after, after[i]) ? after[i] : before[i];
}
