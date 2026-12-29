import { router } from '@inertiajs/react';

// Per tab, so "back" on a work item page means the view this tab came from,
// with what its filter bar narrowed it by.
const key = (project: string) => `view:${project}`;

/** `search` is the view's query string, empty or from "?". */
export function rememberView(project: string, view: string, search: string) {
    try {
        sessionStorage.setItem(key(project), `${view}${search}`);
    } catch {
        // Storage can be unavailable; the first view is the fallback.
    }
}

/** The view this tab showed last, and its query string. */
export function lastView(project: string): { view: string; search: string } | null {
    try {
        const saved = sessionStorage.getItem(key(project));
        if (!saved) return null;
        const at = saved.indexOf('?');
        return at < 0 ? { view: saved, search: '' } : { view: saved.slice(0, at), search: saved.slice(at) };
    } catch {
        return null;
    }
}

const scroller = () => document.querySelector<HTMLElement>('[scroll-region]');

/** Notes how far a view is scrolled, for `returnTo`. */
export function savePlace(project: string, view: string) {
    const el = scroller();
    if (!el) return;
    try {
        sessionStorage.setItem(`scroll:${project}`, JSON.stringify([view, el.scrollLeft, el.scrollTop]));
    } catch {
        // Storage can be unavailable; the view opens at its top.
    }
}

/** Opens a view again as it was left, with the focus on the work item the person comes back from. */
export function returnTo(project: string, view: string, url: string, item: number) {
    router.visit(url, {
        // Inertia scrolls a new page to its top, so this comes after it.
        onSuccess: () => {
            try {
                const saved = JSON.parse(sessionStorage.getItem(`scroll:${project}`) ?? '[]') as [
                    string,
                    number,
                    number,
                ];
                if (saved[0] === view) scroller()?.scrollTo(saved[1], saved[2]);
            } catch {
                // As above.
            }
            const el = document.querySelector<HTMLElement>(`[data-place="${item}"]`);
            el?.focus({ preventScroll: true });
            el?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
        },
    });
}
