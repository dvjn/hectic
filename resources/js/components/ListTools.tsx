import { Link, router, usePage } from '@inertiajs/react';
import {
    Pagination,
    PaginationItem,
    PaginationList,
    PaginationNext,
    PaginationPrevious,
} from '@ui-sdk/react/pagination';
import { Search } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useKeys } from '@/components/keys';
import { buttonClass, Kbd } from '@/components/ui/button';
import { TextInput } from '@/components/ui/field';
import type { Paged } from '@/types';

const at = (path: string, q: string, page = 1) => {
    const params = new URLSearchParams();
    if (q) params.set('q', q);
    if (page > 1) params.set('page', String(page));
    const query = params.toString();
    return query ? `${path}?${query}` : path;
};

/** The footer key of a page with a `ListSearch`. */
export const searchKey: [string, string] = ['/', 'search'];

/**
 * Searches a page's list on the server as someone types: `?q=` in the URL, and
 * a reload of only the props named, so what else is on the page stays as it is.
 */
export function ListSearch({ q, only, label }: { q: string; only: string[]; label: string }) {
    const path = usePage().url.split('?')[0];
    const [text, setText] = useState(q);
    const input = useRef<HTMLInputElement>(null);
    const want = text.trim();
    useEffect(() => {
        if (want === q) return;
        const timer = setTimeout(
            () =>
                router.get(
                    at(path, want),
                    {},
                    { only: [...only, 'q'], preserveState: true, preserveScroll: true, replace: true },
                ),
            200,
        );
        return () => clearTimeout(timer);
    }, [want, q, path]);
    useKeys(useMemo(() => ({ '/': () => input.current?.focus() }), []));
    return (
        <div className="relative w-full md:w-64">
            <Search size={14} aria-hidden="true" className="pointer-events-none absolute top-2.25 left-2 text-mute" />
            <TextInput
                ref={input}
                type="search"
                aria-label={label}
                aria-keyshortcuts="/"
                placeholder={label}
                value={text}
                onChange={(e) => setText(e.target.value)}
                onKeyDown={(e) => {
                    if (e.key !== 'Escape') return;
                    setText('');
                    e.currentTarget.blur();
                }}
                className="pr-8 pl-7 [&::-webkit-search-cancel-button]:hidden"
            />
            <span className="pointer-events-none absolute top-1.5 right-1.5 max-md:hidden">
                <Kbd>/</Kbd>
            </span>
        </div>
    );
}

/** Which rows of the list are showing, with Previous and Next once there's more than a page. */
export function Pager({ page, q, only }: { page: Paged<unknown>; q: string; only: string[] }) {
    const path = usePage().url.split('?')[0];
    if (page.last_page <= 1) return null;
    const step = `${buttonClass('secondary')} data-disabled:pointer-events-none`;
    const link = <Link only={[...only, 'q']} preserveState />;
    return (
        <Pagination
            aria-label="Pages"
            page={page.current_page}
            pageCount={page.last_page}
            getHref={(n) => at(path, q, n)}
            className="flex flex-wrap items-center gap-3"
        >
            <span className="text-mute">
                {page.from}–{page.to} of {page.total}
            </span>
            <PaginationList className="flex gap-2">
                {() => (
                    <>
                        <PaginationItem>
                            <PaginationPrevious className={step} render={link}>
                                Previous
                            </PaginationPrevious>
                        </PaginationItem>
                        <PaginationItem>
                            <PaginationNext className={step} render={link}>
                                Next
                            </PaginationNext>
                        </PaginationItem>
                    </>
                )}
            </PaginationList>
        </Pagination>
    );
}

/** A list's last line when it has no rows: nothing matches the search, or there's nothing yet. */
export function emptyText(q: string, none: string) {
    return q ? `Nothing matches “${q}”.` : none;
}
