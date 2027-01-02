import { Link, router } from '@inertiajs/react';
import { createHoverCardController, HoverCard, HoverCardContent, HoverCardTrigger } from '@ui-sdk/react/hover-card';
import { useEffect, useRef, useState, type ComponentProps } from 'react';
import { flushSync } from 'react-dom';

import { fade, popup } from '@/components/ui/styles';

import type { WorkItemRef } from '@/types';

interface Preview {
    key: string;
    title: string;
    description: string;
    type: string;
    status: string;
}

interface Previewed {
    item: Pick<WorkItemRef, 'key' | 'title'>;
    /** Opens beside it, not under the pointer, so what's below it stays in view. */
    beside?: boolean;
}

const card = createHoverCardController<Previewed>();

/** A row or card that shows a work item, as `render`. Resting the pointer on it previews the work item. */
export function WorkItemPreview({ item, beside, ...props }: ComponentProps<typeof HoverCardTrigger> & Previewed) {
    return <HoverCardTrigger data-preview="row" {...props} controller={card} payload={{ item, beside }} />;
}

/** A link to a work item by key. Pausing on it, or keyboard focus, previews the work item. */
export function WorkItemLink({
    item,
    base,
    children = item.key,
    ...props
}: Omit<ComponentProps<typeof Link>, 'href'> & { item: WorkItemRef; base: string }) {
    return (
        <WorkItemPreview
            item={item}
            data-preview="key"
            render={
                <Link {...props} href={`${base}/items/${item.key}`}>
                    {children}
                </Link>
            }
        />
    );
}

/** The card every preview on a page shares, filled from the `preview` prop when it opens. */
export function WorkItemCard() {
    const [delay, setDelay] = useState(400);
    const [shown, setShown] = useState<Previewed & { anchor: { getBoundingClientRect: () => DOMRect } }>();
    const [loaded, setLoaded] = useState<Preview | null>(null);
    const pointer = useRef({ x: 0, movedAt: 0 });
    const usedAt = useRef(0);

    useEffect(() => {
        const controller = new AbortController();
        const on = <K extends keyof DocumentEventMap>(type: K, run: (e: DocumentEventMap[K]) => void) =>
            document.addEventListener(type, run, { capture: true, signal: controller.signal });
        // A press or a key means someone is doing something else, such as dragging the row.
        on('pointerdown', (e) => {
            if ((e.target as Element).closest('[data-slot=hover-card-content]')) return;
            usedAt.current = e.timeStamp;
            card.close();
        });
        on('keydown', (e) => {
            usedAt.current = e.timeStamp;
            // Not Ctrl+C, which copies from the card.
            if (e.ctrlKey || e.metaKey) return;
            // Escape closes the card alone, and leaves focus where it is.
            if (e.key === 'Escape' && card.isOpen()) {
                e.preventDefault();
                e.stopImmediatePropagation();
            }
            card.close();
        });
        on('pointermove', (e) => {
            pointer.current = { x: e.clientX, movedAt: e.timeStamp };
        });
        on('pointerover', (e) => {
            const over = (e.target as Element).closest<HTMLElement>('[data-preview]');
            if (!over) return;
            // An open card would hop to each work item the pointer crosses; every one waits its own pause.
            if (over.dataset.open === undefined) card.close();
            // In time for the pointerenter that follows, which starts the wait.
            flushSync(() => setDelay(over.dataset.preview === 'key' ? 400 : 600));
        });
        return () => controller.abort();
    }, []);

    const load = (key: string) =>
        router.reload({
            only: ['preview'],
            data: { preview: key },
            preserveUrl: true,
            onSuccess: (page) => {
                if (card.getPayload()?.item.key === key) setLoaded((page.props.preview as Preview | null) ?? null);
            },
        });
    const preview = loaded?.key === shown?.item.key ? loaded : null;

    return (
        <HoverCard
            controller={card}
            delay={delay}
            onOpenChange={(open, details) => {
                if (!open) return;
                const event = details.event as PointerEvent | FocusEvent;
                const trigger = event.target as HTMLElement;
                const wanted =
                    details.reason === 'trigger-focus'
                        ? trigger.dataset.preview === 'key'
                        : // Not while dragging, nor where a page changed under a pointer that didn't move.
                          !(event as PointerEvent).buttons && pointer.current.movedAt > usedAt.current;
                if (
                    !wanted ||
                    event.timeStamp < usedAt.current ||
                    // Its own menu is open, or a work item is picked up with Space.
                    trigger.ariaExpanded === 'true' ||
                    document.querySelector('[data-moving]')
                ) {
                    details.cancel();
                    return;
                }
                const next = card.getPayload()!;
                // Under the pointer, since a row is wide.
                const x = pointer.current.x - trigger.getBoundingClientRect().left;
                const spot = () => {
                    const box = trigger.getBoundingClientRect();
                    return new DOMRect(box.left + x, box.top, 0, box.height);
                };
                const atTrigger = next.beside || details.reason === 'trigger-focus';
                setShown({ ...next, anchor: atTrigger ? trigger : { getBoundingClientRect: spot } });
                load(next.item.key);
            }}
        >
            <HoverCardContent
                side={shown?.beside ? 'right' : 'bottom'}
                align="start"
                anchor={shown?.anchor}
                collisionPadding={16}
                className={`flex w-80 flex-col gap-1 px-3 py-2 ${popup} ${fade}`}
            >
                {shown && (
                    <>
                        <p className="text-meta text-mute">
                            {[shown.item.key, preview?.type, preview?.status].filter(Boolean).join(' · ')}
                        </p>
                        <p className="line-clamp-3 font-semibold wrap-anywhere">{preview?.title ?? shown.item.title}</p>
                        {preview?.description && <p className="line-clamp-4 wrap-anywhere">{preview.description}</p>}
                    </>
                )}
            </HoverCardContent>
        </HoverCard>
    );
}
