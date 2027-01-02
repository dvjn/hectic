import { Link, router } from '@inertiajs/react';
import { Ellipsis, Settings, Shield } from 'lucide-react';
import { Fragment, useState } from 'react';
import { emptyText, ListSearch, Pager, searchKey } from '@/components/ListTools';
import { PageBody, PageSection } from '@/components/PageBody';
import { adminSection } from '@/components/shell/sections';
import { Button, IconButton } from '@/components/ui/button';
import { Picker } from '@/components/ui/combobox';
import { Menu } from '@/components/ui/menu';
import { focusRing } from '@/components/ui/styles';
import { usePeopleSearch } from '@/components/useWorkItemSearch';
import { row, Table } from '@/components/ui/table';
import { AppShell } from '@/layouts/AppShell';
import type { Paged, WorkspaceRole } from '@/types';

interface Workspace {
    id: number;
    name: string;
    slug: string;
    /** The first of its admins by name, or "" when it has none. */
    admin: string;
    admins: number;
    members: number;
    sso: 'on' | 'off' | 'none';
    domains: string;
    /** The admin's own role in it, if they're a member. */
    role: WorkspaceRole | null;
}

interface Props {
    workspaces: Paged<Workspace>;
    q: string;
}

const only = ['workspaces'];
const head = ['Name', 'Admins', 'Members', 'SSO', 'Verified domains', ''];

export default function Workspaces({ workspaces, q }: Props) {
    const [promoting, setPromoting] = useState<number | null>(null);
    return (
        <AppShell section={adminSection} keys={[searchKey]}>
            <PageBody>
                <PageSection lead="Every workspace on this instance. You open only the ones you're a member of. Make Admin gives one of a workspace's members the admin role, for a workspace whose admins have gone.">
                    <ListSearch q={q} only={only} label="Search workspaces" />
                    <Table head={head} empty={workspaces.data.length ? undefined : emptyText(q, 'No workspaces.')}>
                        {workspaces.data.map((w) => (
                            <Fragment key={w.id}>
                                <tr className={row}>
                                    <td className="pr-4">
                                        {w.role ? (
                                            <Link
                                                href={`/w/${w.slug}`}
                                                className={`font-semibold hover:text-accent-text ${focusRing}`}
                                            >
                                                {w.name}
                                            </Link>
                                        ) : (
                                            <span className="font-semibold">{w.name}</span>
                                        )}
                                    </td>
                                    <td className="pr-4 text-mute">
                                        {w.admins === 0
                                            ? 'None'
                                            : w.admins === 1
                                              ? w.admin
                                              : `${w.admin} +${w.admins - 1}`}
                                    </td>
                                    <td className="pr-4 text-mute">{w.members}</td>
                                    <td className="pr-4 text-mute">{{ on: 'On', off: 'Off', none: 'None' }[w.sso]}</td>
                                    <td className="pr-4 text-mute">{w.domains || 'None'}</td>
                                    <td className="w-px text-right">
                                        <Menu
                                            trigger={
                                                <IconButton label={`Actions for ${w.name}`}>
                                                    <Ellipsis size={14} aria-hidden="true" />
                                                </IconButton>
                                            }
                                            actions={[
                                                ...(w.role === 'admin'
                                                    ? [
                                                          {
                                                              label: 'Settings',
                                                              icon: Settings,
                                                              onSelect: () => router.visit(`/w/${w.slug}/settings`),
                                                          },
                                                      ]
                                                    : []),
                                                {
                                                    label: 'Make Admin',
                                                    icon: Shield,
                                                    onSelect: () => setPromoting(w.id),
                                                },
                                            ]}
                                        />
                                    </td>
                                </tr>
                                {promoting === w.id && (
                                    <tr>
                                        <td colSpan={head.length} className="pb-2">
                                            <MakeAdmin workspace={w} onDone={() => setPromoting(null)} />
                                        </td>
                                    </tr>
                                )}
                            </Fragment>
                        ))}
                    </Table>
                    <Pager page={workspaces} q={q} only={only} />
                </PageSection>
            </PageBody>
        </AppShell>
    );
}

/** A picker over the workspace's members: picking one makes them an admin. */
function MakeAdmin({ workspace: w, onDone }: { workspace: Workspace; onDone: () => void }) {
    const search = usePeopleSearch({ workspace: String(w.id) });
    const [error, setError] = useState('');
    const [processing, setProcessing] = useState(false);
    return (
        <div className="flex flex-col gap-1">
            <div className="flex items-center gap-2">
                <div className="w-64">
                    <Picker
                        label={`New admin of ${w.name}`}
                        placeholder="Pick a member"
                        search={search}
                        options={search.items.map((u) => ({ value: String(u.id), label: `${u.name} @${u.handle}` }))}
                        selected={[]}
                        value={null}
                        onChange={(user) => {
                            if (!user || processing) return;
                            setError('');
                            setProcessing(true);
                            router.put(
                                `/admin/workspaces/${w.id}/admins`,
                                { user: Number(user) },
                                {
                                    preserveScroll: true,
                                    onSuccess: onDone,
                                    onError: (e) => setError(e.user ?? ''),
                                    onFinish: () => setProcessing(false),
                                },
                            );
                        }}
                    />
                </div>
                <Button variant="ghost" onClick={onDone}>
                    Cancel
                </Button>
            </div>
            {error && (
                <p role="alert" className="text-danger">
                    {error}
                </p>
            )}
        </div>
    );
}
