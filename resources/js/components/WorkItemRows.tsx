import { Link } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { IconColumn, Named } from '@/components/Icon';
import { statusIcon, statusLabel, typeIcon } from '@/components/schema';
import { focusRing } from '@/components/ui/styles';
import { WorkItemNav, WorkItemNavItem } from '@/components/ui/work-item-nav';
import { WorkItemPreview } from '@/components/WorkItemLink';

import type { Schema } from '@/types';

export interface WorkItemRow {
    id: number;
    key: string;
    title: string;
    type: string;
    status: string;
}

/** Work items listed on another's page: key, title and status, which goes under the title on a phone. */
export function WorkItemRows({
    label,
    schema,
    items,
    base,
    action,
}: {
    label: string;
    schema: Schema;
    items: WorkItemRow[];
    base: string;
    /** A button at the end of each row. */
    action?: (item: WorkItemRow) => ReactNode;
}) {
    const lead = items.some((t) => typeIcon(schema, t.type));
    return (
        <WorkItemNav
            aria-label={label}
            enterFirst={false}
            className={`grid gap-x-3 ${action ? 'grid-cols-[auto_minmax(0,1fr)_auto] md:grid-cols-[auto_minmax(0,1fr)_auto_auto]' : 'grid-cols-[auto_minmax(0,1fr)] md:grid-cols-[auto_minmax(0,1fr)_auto]'}`}
        >
            {items.map((t) => (
                <div key={t.id} className="col-span-full grid grid-cols-subgrid items-center hover:bg-soft">
                    <WorkItemNavItem
                        value={String(t.id)}
                        render={<WorkItemPreview item={t} render={<Link href={`${base}/items/${t.key}`} />} />}
                        className={`col-span-2 grid min-h-row grid-cols-subgrid items-center max-md:py-1 md:col-span-3 ${focusRing}`}
                    >
                        <span className="flex items-center gap-2 whitespace-nowrap text-mute">
                            {lead && <IconColumn icon={typeIcon(schema, t.type)} />}
                            {t.key}
                        </span>
                        <span className="truncate">{t.title}</span>
                        <span className="truncate text-mute max-md:col-start-2">
                            <Named icon={statusIcon(schema, t.type, t.status)}>
                                {statusLabel(schema, t.type, t.status)}
                            </Named>
                        </span>
                    </WorkItemNavItem>
                    {action?.(t)}
                </div>
            ))}
        </WorkItemNav>
    );
}
