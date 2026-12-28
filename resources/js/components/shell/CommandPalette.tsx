import { fuzzyScore } from '@ui-sdk/core/text-match';
import {
    Command,
    CommandEmpty,
    CommandGroup,
    CommandGroupLabel,
    CommandInput,
    CommandItem,
    CommandItemIcon,
    CommandList,
    CommandStatus,
} from '@ui-sdk/react/command';
import { Dialog, DialogBackdrop, DialogContent, DialogTitle } from '@ui-sdk/react/dialog';
import { FileText, Search, type LucideIcon } from 'lucide-react';
import { router } from '@inertiajs/react';
import { useEffect } from 'react';
import { useFoundSearch } from '@/components/useWorkItemSearch';
import { fade, item } from '@/components/ui/styles';

/** The window event that opens the palette, for a control outside the shell, such as the sidebar's Search row. */
export const openPalette = 'hectic:palette';

export interface PaletteItem {
    label: string;
    onSelect: () => void;
    icon?: LucideIcon;
    /** More words it's found by, such as a view's name. */
    keywords?: string[];
}

export interface PaletteGroup {
    label: string;
    items: PaletteItem[];
}

// Work items come from the server already matched, so only the rest are
// narrowed here.
const found = 'found:';
const filter = (it: { value: unknown; label: string; keywords?: string[] }, query: string) =>
    String(it.value).startsWith(found)
        ? 1
        : Math.max(fuzzyScore(it.label, query), ...(it.keywords ?? []).map((k) => fuzzyScore(k, query) * 0.9));

/**
 * Ctrl+K (⌘K): what can be done from here, and where can be gone, in one
 * searchable list. In a project, what's typed also finds its work items by key
 * or title.
 */
export function CommandPalette({
    open,
    onOpenChange,
    groups,
    items,
}: {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    groups: PaletteGroup[];
    /** The open project's work items path, to search them; none outside a project. */
    items?: string;
}) {
    const search = useFoundSearch();
    useEffect(() => {
        if (!open) search.setQuery('');
    }, [open]);
    const actions = new Map<string, () => void>();
    groups.forEach((g, i) => g.items.forEach((it, j) => actions.set(`${i}:${j}`, it.onSelect)));
    for (const w of search.items) actions.set(found + w.key, () => router.visit(`${items}/${w.key}`));

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogBackdrop className={`fixed inset-0 z-40 bg-black/45 ${fade}`} />
            <DialogContent
                className={`fixed inset-x-4 top-1/8 z-50 mx-auto flex max-h-3/4 max-w-140 flex-col border border-line bg-bg text-fg shadow-dialog ${fade}`}
            >
                <DialogTitle className="sr-only">Commands</DialogTitle>
                <Command
                    filter={filter}
                    status={items ? search.status : undefined}
                    onQueryChange={(q) => items && search.setQuery(q.trim())}
                    onAction={(value) => {
                        onOpenChange(false);
                        actions.get(value)?.();
                    }}
                    className="flex min-h-0 flex-col"
                >
                    <div className="flex h-bar flex-none items-center gap-2 border-b border-line px-4">
                        <Search size={14} aria-hidden="true" className="flex-none text-mute" />
                        <CommandInput
                            aria-label="Search commands"
                            placeholder={items ? 'Search commands, views or work items…' : 'Search commands…'}
                            className="h-full min-w-0 flex-1 bg-transparent outline-none placeholder:text-mute"
                        />
                    </div>
                    <CommandStatus className="sr-only">
                        {(state) => (state.loading ? 'Searching…' : null)}
                    </CommandStatus>
                    <CommandEmpty className="text-mute not-empty:px-4 not-empty:py-3">
                        {(state) => (state.empty && !state.loading ? `Nothing matches “${state.query}”.` : null)}
                    </CommandEmpty>
                    <CommandList className="min-h-0 overflow-y-auto p-1">
                        {groups.map((g, i) => (
                            <CommandGroup key={g.label} className="mb-1">
                                <CommandGroupLabel className="flex h-row items-center px-2 text-meta tracking-wider text-mute uppercase">
                                    {g.label}
                                </CommandGroupLabel>
                                {g.items.map((it, j) => (
                                    <CommandItem
                                        key={`${i}:${j}`}
                                        value={`${i}:${j}`}
                                        label={it.label}
                                        keywords={it.keywords}
                                        className={item}
                                    >
                                        <CommandItemIcon className="flex w-3.5 flex-none text-mute">
                                            {it.icon && <it.icon size={14} />}
                                        </CommandItemIcon>
                                        <span className="truncate">{it.label}</span>
                                    </CommandItem>
                                ))}
                            </CommandGroup>
                        ))}
                        {items && search.items.length > 0 && (
                            <CommandGroup className="mb-1">
                                <CommandGroupLabel className="flex h-row items-center px-2 text-meta tracking-wider text-mute uppercase">
                                    Work Items
                                </CommandGroupLabel>
                                {search.items.map((w) => (
                                    <CommandItem
                                        key={w.key}
                                        value={found + w.key}
                                        label={`${w.key} ${w.title}`}
                                        className={item}
                                    >
                                        <CommandItemIcon className="flex w-3.5 flex-none text-mute">
                                            <FileText size={14} />
                                        </CommandItemIcon>
                                        <span className="truncate">{w.title}</span>
                                        <span className="ml-auto flex-none text-mute">{w.key}</span>
                                    </CommandItem>
                                ))}
                            </CommandGroup>
                        )}
                    </CommandList>
                </Command>
            </DialogContent>
        </Dialog>
    );
}
