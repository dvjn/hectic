import { router } from '@inertiajs/react';
import { useAsyncOptions } from '@ui-sdk/react/async-options';
import type { Option } from '@/components/ui/select';
import type { UserRef, WorkItemRef } from '@/types';

export interface Matches {
    pick: string;
    q: string;
    items: WorkItemRef[];
}

// What a picker offers for what's typed, from a partial reload of one of the
// page's optional props.
function usePropSearch<T>(prop: string, data: Record<string, string>, read: (value: unknown) => T[], param = 'q') {
    return useAsyncOptions<T>(
        (q, { signal }) =>
            new Promise((resolve, reject) => {
                router.reload({
                    only: [prop],
                    data: { ...data, [param]: q },
                    preserveUrl: true,
                    onCancelToken: (token) => signal.addEventListener('abort', () => token.cancel()),
                    onCancel: () => reject(signal.reason),
                    onSuccess: (page) => resolve(read(page.props[prop])),
                    onError: () => reject(new Error("Couldn't search")),
                });
            }),
    );
}

// The work items a picker may hold that match what's typed, from the `matches`
// prop. `pick` names the picker for the server: "field:sprint", "input:Split",
// "parent:story" or "filter:sprint".
export function useWorkItemSearch(pick: string) {
    return usePropSearch<WorkItemRef>('matches', { pick }, (v) => (v as Matches | undefined)?.items ?? []);
}

// A workspace's members whose name or handle matches what's typed, from the
// `people` prop. `data` names the workspace on a page that lists several.
export function usePeopleSearch(data: Record<string, string> = {}) {
    return usePropSearch<UserRef>('people', data, (v) => (v as UserRef[] | undefined) ?? []);
}

// The tags, or the items of a list field, that a view's work items may be
// narrowed by and that match what's typed, from the `held` prop.
export function useHeldSearch(field: string) {
    return usePropSearch<Option>('held', { pick: field }, (v) => (v as Option[] | undefined) ?? []);
}

// The project's work items whose key or title holds what's typed in the
// command palette, from the `found` prop every project page shares.
export function useFoundSearch() {
    return usePropSearch<WorkItemRef>(
        'found',
        {},
        (v) => (v as { items?: WorkItemRef[] } | undefined)?.items ?? [],
        'find',
    );
}
