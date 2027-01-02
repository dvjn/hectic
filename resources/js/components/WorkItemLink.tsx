import { Link, router } from '@inertiajs/react';
import { HoverCard, HoverCardContent, HoverCardTrigger } from '@ui-sdk/react/hover-card';
import { useState, type ComponentProps, type SyntheticEvent } from 'react';

import { fade, popup } from '@/components/ui/styles';

import type { WorkItemRef } from '@/types';

interface Preview {
    key: string;
    title: string;
    type: string;
    status: string;
    people: { field: string; names: string[] }[];
}

// The card is inside a row that opens or drags its own work item; React passes
// the row what happens in the card.
const keep = (e: SyntheticEvent) => e.stopPropagation();

/** A link to a work item by key. Pausing on it shows what the work item is, from the `preview` prop. */
export function WorkItemLink({
    item,
    base,
    children = item.key,
    ...props
}: Omit<ComponentProps<typeof Link>, 'href'> & { item: WorkItemRef; base: string }) {
    const [preview, setPreview] = useState<Preview | null>(null);
    const load = () =>
        router.reload({
            only: ['preview'],
            data: { preview: item.key },
            preserveUrl: true,
            onSuccess: (page) => setPreview((page.props.preview as Preview | null) ?? null),
        });
    return (
        <HoverCard delay={400} onOpenChange={(open) => open && load()}>
            <HoverCardTrigger
                render={
                    <Link {...props} href={`${base}/items/${item.key}`}>
                        {children}
                    </Link>
                }
            />
            <HoverCardContent
                align="start"
                collisionPadding={16}
                onClick={keep}
                onPointerDown={keep}
                className={`flex w-80 flex-col gap-1 px-3 py-2 ${popup} ${fade}`}
            >
                <p className="text-meta text-mute">
                    {[item.key, preview?.type, preview?.status].filter(Boolean).join(' · ')}
                </p>
                <p className="line-clamp-3 font-semibold wrap-anywhere">{preview?.title ?? item.title}</p>
                {preview?.people.map((p) => (
                    <p key={p.field} className="truncate text-mute">
                        {p.field} <span className="text-fg">{p.names.join(', ')}</span>
                    </p>
                ))}
            </HoverCardContent>
        </HoverCard>
    );
}
