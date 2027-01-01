import { router } from '@inertiajs/react';
import { Plus } from 'lucide-react';
import { useState } from 'react';

import { useCan } from '@/components/access';
import { typeLabel } from '@/components/schema';
import { Button } from '@/components/ui/button';
import { heading } from '@/components/ui/styles';
import { NewWorkItemDialog, type NewWorkItemDraft } from '@/components/WorkItemDialogs';
import { WorkItemRows, type WorkItemRow } from '@/components/WorkItemRows';

import type { Schema, WorkItem } from '@/types';

export interface ChildrenPage {
    items: WorkItemRow[];
    total: number;
}

/** The work items under this one, oldest first, 50 at a time. */
export function Children({
    schema,
    item,
    page,
    base,
}: {
    schema: Schema;
    item: WorkItem;
    page: ChildrenPage;
    base: string;
}) {
    const canEdit = useCan('editor');
    const [draft, setDraft] = useState<NewWorkItemDraft | null>(null);
    const [loading, setLoading] = useState(false);
    const types = schema.types.find((t) => t.name === item.type)?.children ?? [];
    if (types.length === 0 && page.total === 0) return null;

    const showMore = () => {
        setLoading(true);
        router.reload({
            only: ['childItems'],
            data: { after: page.items[page.items.length - 1].id },
            preserveUrl: true,
            onFinish: () => setLoading(false),
        });
    };

    return (
        <div className="flex flex-col">
            <div className="box-content flex h-control items-center gap-2 border-b border-line pb-2">
                <h2 className={heading}>Children</h2>
                {page.total > 0 && <span className="text-meta text-mute">{page.total}</span>}
                {canEdit && types.length > 0 && (
                    <Button
                        className="ml-auto"
                        onClick={() => setDraft({ type: types[0], title: '', types, parent_id: item.id })}
                    >
                        <Plus size={14} aria-hidden="true" className="text-mute" />
                        {types.length === 1 ? `New ${typeLabel(schema, types[0])}` : 'New Work Item'}
                    </Button>
                )}
            </div>
            {page.items.length > 0 && <WorkItemRows label="Children" schema={schema} items={page.items} base={base} />}
            {page.items.length < page.total && (
                <Button onClick={showMore} disabled={loading} className="mt-2 self-start">
                    Show More
                </Button>
            )}
            <NewWorkItemDialog
                open={draft !== null}
                onClose={() => setDraft(null)}
                schema={schema}
                people={[]}
                items={[item]}
                action={`${base}/items`}
                draft={draft ?? undefined}
            />
        </div>
    );
}
