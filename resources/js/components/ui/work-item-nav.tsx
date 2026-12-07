import { createRovingFocus, definePrimitive, selects, spatialMove } from '@ui-sdk/core';
import { createParts } from '@ui-sdk/react/primitive';
import { useEffect, useRef, type ComponentProps } from 'react';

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

/**
 * The page's work items as one keyboard group. While nothing on the page has focus,
 * Tab or an arrow key enters here first, ahead of the sidebar.
 */
export function WorkItemNav(props: ComponentProps<typeof Root>) {
    const ref = useRef<HTMLDivElement>(null);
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
    }, []);
    return <Root ref={ref} {...props} />;
}

export const WorkItemNavItem = Item;
