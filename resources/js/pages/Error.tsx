import { Link, usePage } from '@inertiajs/react';
import { PageBody } from '@/components/PageBody';
import {
    accountSection,
    adminSection,
    projectSection,
    workspaceSection,
    type Section,
} from '@/components/shell/sections';
import { focusRing } from '@/components/ui/styles';
import { AppShell } from '@/layouts/AppShell';
import type { SharedProps, Shell } from '@/types';

interface Props {
    error: { status: number; message: string };
    /** What wasn't found, and the key a re-keyed work item has now. */
    missing?: { name: string; now: string };
}

export default function Error({ error, missing }: Props) {
    const page = usePage<SharedProps & Partial<Shell>>();
    const { user, workspace, current } = page.props;
    if (!user || (error.status !== 404 && error.status !== 403)) {
        return (
            <main className="flex min-h-screen items-center justify-center gap-4 p-6">
                <span className="border-r border-current/15 pr-4 text-lg font-medium">{error.status}</span>
                <p className="text-sm opacity-70">{error.message}</p>
            </main>
        );
    }
    return (
        <AppShell section={sectionOf(page.url.split('?')[0], page.props)} title={missing?.name ?? error.message}>
            <PageBody>
                {missing?.now ? (
                    <p>
                        {missing.name} is now{' '}
                        <Link
                            href={`/w/${workspace?.slug}/${current}/items/${missing.now}`}
                            className={`text-accent-text hover:underline ${focusRing}`}
                        >
                            {missing.now}
                        </Link>
                        .
                    </p>
                ) : (
                    <p className="text-mute">
                        {error.status === 404
                            ? `${missing?.name ?? 'Page'} not found.`
                            : 'You don’t have access to this page.'}
                    </p>
                )}
            </PageBody>
        </AppShell>
    );
}

/** The settings level the path is in, when the person can open it. */
function sectionOf(
    path: string,
    { user, workspace, current, role }: SharedProps & Partial<Shell>,
): Section | undefined {
    const under = (at: string) => path === at || path.startsWith(`${at}/`);
    if (under('/account') || under('/workspaces')) return accountSection;
    if (under('/admin')) return user?.admin ? adminSection : undefined;
    if (!workspace) return undefined;
    const base = `/w/${workspace.slug}`;
    if (under(`${base}/settings`)) return workspace.role === 'member' ? undefined : workspaceSection(workspace.slug);
    const at = `${base}/${current}`;
    if (current && role === 'maintainer' && (under(`${at}/config`) || under(`${at}/access`))) {
        return projectSection({ workspace, current } as Shell);
    }
    return undefined;
}
