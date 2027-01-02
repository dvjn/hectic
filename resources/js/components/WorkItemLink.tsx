import { Link, router, usePage } from '@inertiajs/react';
import { createHoverCardController, HoverCard, HoverCardContent, HoverCardTrigger } from '@ui-sdk/react/hover-card';
import { useEffect, useRef, useState, type ComponentProps } from 'react';
import { flushSync } from 'react-dom';

import { CardBody } from '@/components/CardBody';
import { Named } from '@/components/Icon';
import { statusIcon, statusLabel, typeIcon, typeLabel } from '@/components/schema';
import { fade, popup } from '@/components/ui/styles';

import type { CardEntry, CardLine, Schema, WorkItem, WorkItemRef } from '@/types';

interface Previewed {
    item: Pick<WorkItemRef, 'key' | 'title'>;
}

// The height of the pointer's arrow, which the card opens below.
const cursor = 16;

const card = createHoverCardController<Previewed>();

/** A row or card that shows a work item, as `render`. Resting the pointer on it previews the work item. */
export function WorkItemPreview({ item, ...props }: ComponentProps<typeof HoverCardTrigger> & Previewed) {
    return <HoverCardTrigger data-preview="row" {...props} controller={card} payload={{ item }} />;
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
    const [loaded, setLoaded] = useState<WorkItem | null>(null);
    const { schema, card: lines = [] } = usePage<{ schema?: Schema; card?: CardLine[] }>().props;
    const pointer = useRef({ x: 0, y: 0, movedAt: 0 });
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
            pointer.current = { x: e.clientX, y: e.clientY, movedAt: e.timeStamp };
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
                if (card.getPayload()?.item.key === key) setLoaded((page.props.preview as WorkItem | null) ?? null);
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
                // At the pointer, over part of the work item, and along with it when it scrolls.
                const from = trigger.getBoundingClientRect();
                const { x, y } = pointer.current;
                const spot = () => {
                    const box = trigger.getBoundingClientRect();
                    return new DOMRect(box.left + x - from.left, box.top + y - from.top, 0, cursor);
                };
                const focused = details.reason === 'trigger-focus';
                setShown({ ...next, anchor: focused ? trigger : { getBoundingClientRect: spot } });
                load(next.item.key);
            }}
        >
            <HoverCardContent
                align="start"
                anchor={shown?.anchor}
                collisionPadding={16}
                className={`flex max-h-(--available-height) w-80 flex-col gap-1 overflow-y-auto px-3 py-2 ${popup} ${fade}`}
            >
                {shown && schema && <PreviewBody schema={schema} item={shown.item} loaded={preview} card={lines} />}
            </HoverCardContent>
        </HoverCard>
    );
}

/** The project's card, or the app's. The key and title show before the rest loads. */
function PreviewBody({
    schema,
    item,
    loaded,
    card,
}: Previewed & { schema: Schema; loaded: WorkItem | null; card: CardLine[] }) {
    if (card.length) {
        const known = ({ name }: CardEntry) => name === 'key' || name === 'title';
        return (
            <CardBody
                schema={schema}
                item={loaded ?? (item as WorkItem)}
                card={loaded ? card : card.map((line) => line.filter(known)).filter((line) => line.length)}
            />
        );
    }
    return (
        <>
            <p className="text-meta text-mute">
                {item.key}
                {loaded && (
                    <>
                        {' · '}
                        <Named icon={typeIcon(schema, loaded.type)}>{typeLabel(schema, loaded.type)}</Named>
                        {' · '}
                        <Named icon={statusIcon(schema, loaded.type, loaded.status)}>
                            {statusLabel(schema, loaded.type, loaded.status)}
                        </Named>
                    </>
                )}
            </p>
            <p className="line-clamp-3 font-semibold wrap-anywhere">{loaded?.title ?? item.title}</p>
            {loaded?.description && <p className="line-clamp-4 wrap-anywhere">{loaded.description}</p>}
        </>
    );
}
