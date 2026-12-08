import { usePage } from '@inertiajs/react';
import type { ProjectRole, Shell } from '@/types';

const ranks: ProjectRole[] = ['viewer', 'editor', 'maintainer'];

/** Whether the signed-in user's role on the open project is at least `min`. */
export function useCan(min: ProjectRole): boolean {
    const { role } = usePage<Partial<Shell>>().props;
    return role !== undefined && ranks.indexOf(role) >= ranks.indexOf(min);
}
