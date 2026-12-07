// Per tab, so "back" on a work item page means the view this tab came from.
const key = (project: string) => `view:${project}`;

export function rememberView(project: string, view: string) {
    try {
        sessionStorage.setItem(key(project), view);
    } catch {
        // Storage can be unavailable; the first view is the fallback.
    }
}

export function lastView(project: string): string | null {
    try {
        return sessionStorage.getItem(key(project));
    } catch {
        return null;
    }
}
