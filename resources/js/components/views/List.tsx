import { router } from '@inertiajs/react';

import { focusRing } from '@/components/ui/styles';
import { WorkItemNav, WorkItemNavItem } from '@/components/ui/work-item-nav';

import type { Schema, WorkItem } from '@/types';

import { attribute, Details, labelOf, RowLink, openRow } from './shared';

export function ListView({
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
                        <th key={n} className="pr-4 font-normal max-md:hidden">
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
                        onClick={(e) => openRow(e, `${base}/items/${t.key}`)}
                        onKeyDown={(e) => e.key === 'Enter' && router.visit(`${base}/items/${t.key}`)}
                        className={`h-control cursor-pointer border-b border-line hover:bg-soft ${focusRing}`}
                    >
                        <td className="pr-6 pl-4 whitespace-nowrap text-mute">{t.key}</td>
                        <td className="pr-4 max-md:py-1">
                            <RowLink href={`${base}/items/${t.key}`}>{t.title}</RowLink>
                            <Details schema={schema} item={t} columns={columns} />
                        </td>
                        {columns.map((n) => (
                            <td key={n} className="pr-4 text-mute max-md:hidden">
                                {attribute(schema, t, n)}
                            </td>
                        ))}
                    </WorkItemNavItem>
                ))}
            </WorkItemNav>
        </table>
    );
}
