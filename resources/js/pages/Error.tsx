import { usePage } from '@inertiajs/react';
import { buttonClass } from '@/components/ui/button';
import { PageBody } from '@/components/PageBody';
import {
    accountSection,
    adminSection,
    projectSection,
    workspaceSection,
    type Section,
} from '@/components/shell/sections';
import { AppShell } from '@/layouts/AppShell';
import { CentredShell } from '@/layouts/CentredShell';
import type { SharedProps, Shell } from '@/types';

interface Props {
    error: { status: number; message: string };
    /** What wasn't found, when the page can say. */
    missing?: string;
    /** Where to try again what failed, when the message says how. */
    retry?: string;
}

/** What a status means to someone who can't do anything about it but try again. */
const reasons: Record<number, [title: string, text: string]> = {
    403: ['No Access', 'You don’t have access to this page.'],
    404: ['Page Not Found', 'Check the address.'],
    419: ['Page Expired', 'Go back, reload the page and try again.'],
    429: ['Too Many Tries', 'Wait a minute, then try again.'],
};
const failed: [string, string] = ['Something Went Wrong', 'Try again in a minute.'];

export default function Error({ error, missing, retry }: Props) {
    const page = usePage<SharedProps & Partial<Shell>>();
    const { user } = page.props;
    if (!user || (error.status !== 404 && error.status !== 403)) {
        const [title, text] = reasons[error.status] ?? failed;
        return (
            <CentredShell title={retry ? failed[0] : title} lead={retry ? error.message : text}>
                <a href={retry ?? '/'} className={buttonClass('primary')}>
                    {retry ? 'Try Again' : 'Go to Hectic'}
                </a>
            </CentredShell>
        );
    }
    return (
        <AppShell section={sectionOf(page.url.split('?')[0], page.props)} title={missing ?? error.message}>
            <PageBody>
                <p className="text-mute">
                    {error.status === 404 ? `${missing ?? 'Page'} not found.` : 'You don’t have access to this page.'}
                </p>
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
