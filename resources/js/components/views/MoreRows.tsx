import { router } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import { Button } from '@/components/ui/button';
import { queryString } from '@/components/views/FilterBar';

import type { Paging } from './shared';

// A list's next rows, loaded as its end scrolls into view or on Load More.
// The URL keeps how many rows the page holds, so returning to it after a
// change shows the same rows.
export function MoreRows({ paging, only }: { paging: Paging; only: string[] }) {
    const [loading, setLoading] = useState(false);
    const end = useRef<HTMLDivElement>(null);
    const more = paging.rows < paging.total;

    const load = () => {
        if (loading || !more) return;
        setLoading(true);
        router.reload({
            only,
            data: { after: paging.rows },
            preserveUrl: true,
            onSuccess: (page) => {
                const url = new URL(window.location.href);
                url.searchParams.set('rows', String((page.props.paging as Paging).rows));
                router.replace({
                    url: url.pathname + queryString(url.searchParams) + url.hash,
                    preserveScroll: true,
                    preserveState: true,
                });
            },
            onFinish: () => setLoading(false),
        });
    };

    useEffect(() => {
        const el = end.current;
        if (!el || !more || loading) return;
        const seen = new IntersectionObserver((entries) => entries.some((e) => e.isIntersecting) && load(), {
            rootMargin: '400px',
        });
        seen.observe(el);
        return () => seen.disconnect();
    }, [paging.rows, more, loading]);

    if (!more) return null;
    return (
        <div ref={end} className="flex items-center gap-3 px-4 py-2 text-mute">
            <Button onClick={load} disabled={loading}>
                Load More
            </Button>
            <span>
                {paging.rows} of {paging.total}
            </span>
        </div>
    );
}
