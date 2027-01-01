import {
    createChange,
    createReorder,
    createRovingFocus,
    definePrimitive,
    selects,
    spatialMove,
    type ChangeDetails,
    type ReorderDraft,
    type ReorderReason,
} from '@ui-sdk/core';
import { createParts } from '@ui-sdk/react/primitive';
import { useEffect, useRef, type ComponentProps, type RefObject } from 'react';
import { flushSync } from 'react-dom';

type State = { focused: string | null };

// One Tab stop for a page's work items; the arrows move to the nearest work item on screen,
// so the same behavior walks a list's rows and a board's columns.
const workItemNav = definePrimitive({
    name: 'work-item-nav',
    state: (): State => ({ focused: null }),
    api: (context) => ({
        roving: createRovingFocus<State, { value: string }>(context, {
            slot: 'item',
            key: 'focused',
            move: spatialMove(),
        }),
    }),
    slots: (slot) => ({
        root: slot({}),
        item: slot<{ value: string }>({
            props: { value: 'string' },
            selects: selects({ focused: ({ key }) => [key, null] }),
            attrs: (state, part) => ({ tabindex: part.api.roving.tabIndex(state, part) }),
            on: {
                keydown: (event, { el, api }) => {
                    // Esc lets go of the list; the next Tab or arrow comes back in.
                    if (event.key === 'Escape') el!.blur();
                    else api.roving.keydown(event, el!);
                },
            },
            bind: (el, part) => part.api.roving.bind(el, part),
        }),
    }),
});

const { Root, Item } = createParts(workItemNav, { root: 'div', item: 'button' });

// While nothing on the page has focus, Tab or an arrow key enters the group first,
// ahead of the sidebar.
function useEnterFirst(ref: RefObject<HTMLElement | null>, enabled = true) {
    useEffect(() => {
        if (!enabled) return;
        const enter = (e: KeyboardEvent) => {
            const idle = !document.activeElement || document.activeElement === document.body;
            const key = (e.key === 'Tab' && !e.shiftKey) || e.key === 'ArrowDown' || e.key === 'ArrowUp';
            if (!idle || !key || e.metaKey || e.ctrlKey || e.altKey) return;
            const stop = ref.current?.querySelector<HTMLElement>('[tabindex="0"]');
            if (!stop) return;
            e.preventDefault();
            stop.focus();
        };
        window.addEventListener('keydown', enter);
        return () => window.removeEventListener('keydown', enter);
    }, [ref, enabled]);
}

/** The page's work items as one keyboard group. `enterFirst` is off where they aren't the page's main content. */
export function WorkItemNav({ enterFirst = true, ...props }: ComponentProps<typeof Root> & { enterFirst?: boolean }) {
    const ref = useRef<HTMLDivElement>(null);
    useEnterFirst(ref, enterFirst);
    return <Root ref={ref} {...props} />;
}

export const WorkItemNavItem = Item;

type OrderState = State & { value: string[]; moving: ReorderDraft | null };

type OrderOptions = {
    value?: string[];
    onValueChange?: (value: string[], details: ChangeDetails<ReorderReason>) => void;
};

// WorkItemNav for work items in an order people give them: a mouse or pen drags one into
// place, or Space picks the focused one up for the arrows to move.
const workItemOrder = definePrimitive({
    name: 'work-item-order',
    options: { value: 'list', onValueChange: 'callback' },
    controlled: ['value'],
    state: (options: OrderOptions): OrderState => ({ focused: null, value: options.value ?? [], moving: null }),
    sync: (options) => (options.value === undefined ? {} : { value: options.value }),
    api: (context) => {
        const change = createChange(context);
        const reorder = createReorder<OrderState, { value: string }>(context, {
            slot: 'item',
            key: 'value',
            draft: 'moving',
            set: (value, details) => change('value', value, details),
            // The new order renders in the same frame as the dragged item's new offset, or the
            // item jumps a row for a frame at every swap.
            step: (commit) => flushSync(commit),
        });
        return {
            roving: createRovingFocus<OrderState, { value: string }>(context, {
                slot: 'item',
                key: 'focused',
                move: spatialMove(),
            }),
            reorder,
            // Whether a work item is picked up from the keyboard.
            holding: () => context.store.get().moving !== null,
        };
    },
    slots: (slot) => ({
        // The order on screen: the draft's while a work item moves.
        root: slot<object, { order: string[] }>({
            state: (state, { api }) => ({ order: api.reorder.order(state) }),
        }),
        item: slot<{ value: string }>({
            props: { value: 'string' },
            selects: selects({ focused: ({ key }) => [key, null] }),
            attrs: (state, part) => ({
                tabindex: part.api.roving.tabIndex(state, part),
                'aria-roledescription': 'sortable item',
                'data-dragging': part.api.reorder.dragging(state, part.key) ? '' : undefined,
                'data-moving': part.api.reorder.moving(state, part.key) ? '' : undefined,
            }),
            on: {
                // Space picks a work item up, the arrows move it and Space or Enter drops it;
                // Enter on its own still opens it.
                keydown: (event, { el, api, key }) => {
                    if ((event.key === ' ' || api.holding()) && api.reorder.keydown(event, key)) return;
                    if (event.key === 'Escape') el!.blur();
                    else api.roving.keydown(event, el!);
                },
                // A finger scrolls the list instead.
                pointerdown: (event, { api, key }) =>
                    event.pointerType !== 'touch' && api.reorder.pointerdown(event, key),
            },
            bind: (el, part) => {
                const cleanups = [part.api.roving.bind(el, part), part.api.reorder.bind(el, part)];
                return () => cleanups.forEach((cleanup) => cleanup());
            },
        }),
    }),
});

const order = createParts(workItemOrder, { root: 'div', item: 'button' });

/** WorkItemNav over work items people put in order, by dragging or picking one up with Space. */
export function WorkItemOrder(props: ComponentProps<typeof order.Root>) {
    const ref = useRef<HTMLDivElement>(null);
    useEnterFirst(ref);
    return <order.Root ref={ref} {...props} />;
}

export const WorkItemOrderItem = order.Item;
