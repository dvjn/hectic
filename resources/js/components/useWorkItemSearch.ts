import { router } from '@inertiajs/react';
import { useAsyncOptions } from '@ui-sdk/react/async-options';
import type { WorkItemRef } from '@/types';

export interface Matches {
    pick: string;
    q: string;
    items: WorkItemRef[];
}

export type Search = ReturnType<typeof useWorkItemSearch>;

// The work items a picker may hold that match what's typed, from a partial
// reload of the page's optional `matches` prop. `pick` names the picker for the
// server: "field:sprint", "input:Split" or "parent:story".
export function useWorkItemSearch(pick: string) {
    return useAsyncOptions<WorkItemRef>(
        (q, { signal }) =>
            new Promise((resolve, reject) => {
                router.reload({
                    only: ['matches'],
                    data: { pick, q },
                    preserveUrl: true,
                    onCancelToken: (token) => signal.addEventListener('abort', () => token.cancel()),
                    onCancel: () => reject(signal.reason),
                    onSuccess: (page) => resolve((page.props.matches as Matches | undefined)?.items ?? []),
                    onError: () => reject(new Error("Couldn't search")),
                });
            }),
    );
}
