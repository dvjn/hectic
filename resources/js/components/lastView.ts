// Per tab, so "back" on a work item page means the view this tab came from,
// with the filter it was on.
const key = (project: string) => `view:${project}`;

export function rememberView(project: string, view: string, filter?: string) {
    try {
        sessionStorage.setItem(key(project), filter ? `${view}?filter=${encodeURIComponent(filter)}` : view);
    } catch {
        // Storage can be unavailable; the first view is the fallback.
    }
}

/** The view this tab showed last, and the query string of its filter. */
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
