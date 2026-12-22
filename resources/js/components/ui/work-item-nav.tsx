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
function useEnterFirst(ref: RefObject<HTMLElement | null>) {
    useEffect(() => {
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
    }, [ref]);
}

/** The page's work items as one keyboard group. */
export function WorkItemNav(props: ComponentProps<typeof Root>) {
    const ref = useRef<HTMLDivElement>(null);
    useEnterFirst(ref);
    return <Root ref={ref} {...props} />;
}

export const WorkItemNavItem = Item;

type OrderState = State & { value: string[]; moving: ReorderDraft | null };

type OrderOptions = {
    value?: string[];
    onValueChange?: (value: string[], details: ChangeDetails<ReorderReason>) => void;
};

// WorkItemNav for work items in an order people give them: a mouse or pen drags one into
// place, and Alt with Up or Down moves the focused one a place. Enter still opens it, so
// the keyboard never picks one up.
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
        });
        return {
            roving: createRovingFocus<OrderState, { value: string }>(context, {
                slot: 'item',
                key: 'focused',
                move: spatialMove(),
            }),
            reorder,
            step(key: string, by: number) {
                const order = context.store.get().value;
                const to = order.indexOf(key) + by;
                return to >= 0 && to < order.length && reorder.move(key, to);
            },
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
                'data-dragging': part.api.reorder.dragging(state, part.key) ? '' : undefined,
            }),
            on: {
                keydown: (event, { el, api, key }) => {
                    if (event.altKey && (event.key === 'ArrowUp' || event.key === 'ArrowDown')) {
                        event.preventDefault();
                        api.step(key, event.key === 'ArrowUp' ? -1 : 1);
                    } else if (event.key === 'Escape') el!.blur();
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

/** WorkItemNav over work items people put in order, by dragging or with Alt+Up and Alt+Down. */
export function WorkItemOrder(props: ComponentProps<typeof order.Root>) {
    const ref = useRef<HTMLDivElement>(null);
    useEnterFirst(ref);
    return <order.Root ref={ref} {...props} />;
}

export const WorkItemOrderItem = order.Item;
