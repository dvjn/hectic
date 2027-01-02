import { Link, router, usePage } from '@inertiajs/react';
import { Ellipsis, LogOut, Plus, Settings } from 'lucide-react';
import { useState } from 'react';
import { emptyText, ListSearch, Pager, searchKey } from '@/components/ListTools';
import { PageBody, PageSection } from '@/components/PageBody';
import { NewWorkspaceDialog } from '@/components/shell/NameDialog';
import { accountSection } from '@/components/shell/sections';
import { Button, IconButton } from '@/components/ui/button';
import { Menu } from '@/components/ui/menu';
import { focusRing } from '@/components/ui/styles';
import { row, Table } from '@/components/ui/table';
import { AppShell } from '@/layouts/AppShell';
import type { Paged, WorkspaceRole } from '@/types';

interface Props {
    memberships: Paged<{ name: string; slug: string; role: WorkspaceRole }>;
    q: string;
}

const only = ['memberships'];

export default function Index({ memberships, q }: Props) {
    const [creating, setCreating] = useState(false);
    const [leaving, setLeaving] = useState<string | null>(null);
    const { errors } = usePage().props;
    return (
        <AppShell section={accountSection} keys={[searchKey]}>
            <PageBody>
                <PageSection>
                    <div className="flex flex-wrap items-center justify-between gap-3">
                        <ListSearch q={q} only={only} label="Search workspaces" />
                        <Button variant="primary" onClick={() => setCreating(true)}>
                            <Plus size={14} aria-hidden="true" />
                            New Workspace
                        </Button>
                    </div>
                    <Table
                        head={['Name', 'Your role', '']}
                        empty={memberships.data.length ? undefined : emptyText(q, "You aren't in a workspace yet.")}
                    >
                        {memberships.data.map((w) => (
                            <tr key={w.slug} className={row}>
                                <td className="pr-4">
                                    <Link
                                        href={`/w/${w.slug}`}
                                        className={`font-semibold hover:text-accent-text ${focusRing}`}
                                    >
                                        {w.name}
                                    </Link>
                                </td>
                                <td className="w-40 pr-4 text-mute">{w.role === 'admin' ? 'Admin' : 'Member'}</td>
                                <td className="w-px text-right whitespace-nowrap">
                                    {leaving === w.slug ? (
                                        <span className="flex flex-col items-end gap-1 py-0.5">
                                            <span className="flex justify-end gap-2">
                                                <Button
                                                    variant="danger"
                                                    onClick={() =>
                                                        router.delete(`/w/${w.slug}/membership`, {
                                                            preserveScroll: true,
                                                            onSuccess: () => setLeaving(null),
                                                        })
                                                    }
                                                >
                                                    Leave {w.name}
                                                </Button>
                                                <Button variant="ghost" onClick={() => setLeaving(null)}>
                                                    Cancel
                                                </Button>
                                            </span>
                                            {errors.leave && (
                                                <p role="alert" className="text-danger whitespace-normal">
                                                    {errors.leave}
                                                </p>
                                            )}
                                        </span>
                                    ) : (
                                        <Menu
                                            trigger={
                                                <IconButton label={`Actions for ${w.name}`}>
                                                    <Ellipsis size={14} aria-hidden="true" />
                                                </IconButton>
                                            }
                                            actions={[
                                                ...(w.role === 'member'
                                                    ? []
                                                    : [
                                                          {
                                                              label: 'Settings',
                                                              icon: Settings,
                                                              onSelect: () => router.visit(`/w/${w.slug}/settings`),
                                                          },
                                                      ]),
                                                {
                                                    label: 'Leave',
                                                    icon: LogOut,
                                                    danger: true,
                                                    separated: w.role !== 'member',
                                                    onSelect: () => setLeaving(w.slug),
                                                },
                                            ]}
                                        />
                                    )}
                                </td>
                            </tr>
                        ))}
                    </Table>
                    <Pager page={memberships} q={q} only={only} />
                </PageSection>
            </PageBody>
            <NewWorkspaceDialog open={creating} onClose={() => setCreating(false)} />
        </AppShell>
    );
}
