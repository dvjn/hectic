import { useEffect } from 'react';

/** The platform's modifier key, as shortcut hints show it. */
export const mod = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.userAgent) ? '⌘' : 'Ctrl';

/** Single-key shortcuts that don't fire while typing or inside a popup. */
export function useKeys(keys: Record<string, () => void>) {
    useEffect(() => {
        const onKey = (e: KeyboardEvent) => {
            const el = e.target as HTMLElement;
            if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
            if (
                el.closest(
                    'input, textarea, select, [contenteditable], [role=dialog], [role=alertdialog], [role=menu], [role=listbox]',
                )
            )
                return;
            const fn = keys[e.key];
            if (fn) {
                e.preventDefault();
                fn();
            }
        };
        window.addEventListener('keydown', onKey);
        return () => window.removeEventListener('keydown', onKey);
    }, [keys]);
}
