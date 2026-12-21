import { Link, router, usePage } from '@inertiajs/react';
import { Box, ChevronsUpDown, LogOut, Plus, Server, User } from 'lucide-react';
import { useState } from 'react';
import { IconButton } from '@/components/ui/button';
import { Menu } from '@/components/ui/menu';
import { focusRing } from '@/components/ui/styles';
import type { SharedProps, Shell } from '@/types';
import { openPalette } from './CommandPalette';
import { NameDialog, NewWorkspaceDialog } from './NameDialog';
import type { Section } from './sections';

const heading =
    'flex h-row flex-none items-center justify-between mb-1 px-4 text-meta tracking-wider text-mute uppercase';

// Hangs an icon button's padding in the gutter, so its icon ends where the chevrons do.
const edge = '-mr-1.25';

/**
 * The sidebar of every signed-in page: the workspace switcher, the workspace's
 * projects with the open one's views, and the user row. It's the same on a
 * page of a `section`, a level of settings; the level is one row, amber while
 * the page is in it: Settings under the switcher or, for maintainers, under the open project,
 * or the user row. Outside a workspace it's the one the user opened last, if
 * any.
 */
export function Sidebar({ section, className = '' }: { section?: Section; className?: string }) {
    const page = usePage<SharedProps & Partial<Shell>>();
    const { workspace, projects = [], current = '', views = [], role } = page.props;
    const { items: workspaces = [], more = false } = page.props.workspaces ?? {};
    const path = page.url.split('?')[0];
    const [dialog, setDialog] = useState<'workspace' | 'project' | null>(null);
    const base = workspace ? `/w/${workspace.slug}` : '';
    const level = section?.at;
    return (
        <aside className={`flex w-64 flex-none flex-col border-r border-line ${className}`}>
            <div className="flex h-bar flex-none items-center gap-2 border-b border-line px-4">
                <span className="font-bold">Hectic</span>
            </div>
            <Menu
                fit
                trigger={
                    <button
                        type="button"
                        className={`flex h-control w-full flex-none cursor-pointer items-center justify-between gap-2 border-b border-line px-4 text-left hover:bg-soft data-open:bg-soft ${focusRing}`}
                    >
                        {workspace ? (
                            <span className="truncate font-semibold">{workspace.name}</span>
                        ) : (
                            <span className="truncate text-mute">Workspaces</span>
                        )}
                        <ChevronsUpDown size={14} aria-hidden="true" className="flex-none text-mute" />
                    </button>
                }
                actions={[
                    ...workspaces.map((w) => ({
                        label: w.name,
                        current: w.slug === workspace?.slug,
                        onSelect: () => router.visit(`/w/${w.slug}`),
                    })),
                    ...(more
                        ? [{ label: 'All Workspaces', icon: Box, onSelect: () => router.visit('/workspaces') }]
                        : []),
                    {
                        label: 'New Workspace',
                        icon: Plus,
                        separated: workspaces.length > 0,
                        onSelect: () => setDialog('workspace'),
                    },
                ]}
            />
            {workspace && workspace.role !== 'member' && (
                <SettingsLink
                    href={`${base}/settings`}
                    on={level === 'workspace'}
                    className="h-control border-b border-line px-4"
                />
            )}
            <button
                type="button"
                onClick={() => window.dispatchEvent(new Event(openPalette))}
                className={`flex h-control w-full flex-none cursor-pointer items-center border-b border-line px-4 text-left text-mute hover:bg-soft hover:text-fg ${focusRing}`}
            >
                Search
            </button>
            <nav className="flex flex-1 flex-col overflow-y-auto py-2">
                {workspace && (
                    <div className={heading}>
                        Projects
                        <IconButton label="New Project" className={edge} onClick={() => setDialog('project')}>
                            <Plus size={14} aria-hidden="true" />
                        </IconButton>
                    </div>
                )}
                {projects.map((p) => {
                    const here = `${base}/${p.key}`;
                    const open = p.key === current;
                    const links = open
                        ? views.map((v, i) => ({
                              href: `${here}/views/${v.name}`,
                              label: v.label,
                              hint: i < 9 ? String(i + 1) : '',
                              on: !section && (path === `${here}/views/${v.name}` || (i === 0 && path === here)),
                          }))
                        : [];
                    const on = open && !section && !links.some((l) => l.on);
                    return (
                        <div key={p.key} className="flex flex-none flex-col">
                            <Link
                                href={here}
                                aria-current={on ? 'page' : undefined}
                                className={`flex h-row items-center gap-2 px-4 font-semibold hover:bg-soft ${focusRing} ${on ? 'text-accent-text' : open ? '' : 'text-mute hover:text-fg'}`}
                            >
                                <span className="min-w-0 flex-1 truncate">{p.name}</span>
                                <span className="text-meta font-normal text-mute">{p.key}</span>
                            </Link>
                            {links.map((l) => (
                                <Link
                                    key={l.href}
                                    href={l.href}
                                    aria-current={l.on ? 'page' : undefined}
                                    aria-keyshortcuts={l.hint || undefined}
                                    className={`flex h-row items-center pr-4 pl-8 hover:bg-soft ${focusRing} ${l.on ? 'text-accent-text' : 'text-mute hover:text-fg'}`}
                                >
                                    <span className="truncate">{l.label}</span>
                                </Link>
                            ))}
                            {open && role === 'maintainer' && (
                                <SettingsLink
                                    href={`${here}/config`}
                                    on={level === 'project'}
                                    className="h-row pr-4 pl-8"
                                />
                            )}
                        </div>
                    );
                })}
            </nav>
            <UserMenu on={level === 'user'} />
            <NewWorkspaceDialog open={dialog === 'workspace'} onClose={() => setDialog(null)} />
            {workspace && (
                <NameDialog
                    open={dialog === 'project'}
                    onClose={() => setDialog(null)}
                    title="New Project"
                    action={`${base}/projects`}
                    fields={[
                        ['name', 'Name'],
                        ['key', 'Key, 2–10 letters'],
                    ]}
                    note="Starts with a simple config you can edit."
                />
            )}
        </aside>
    );
}

/** A level of settings as one row; its pages are the tabs in the header. */
function SettingsLink({ href, on, className }: { href: string; on: boolean; className: string }) {
    return (
        <Link
            href={href}
            className={`flex flex-none items-center hover:bg-soft ${className} ${focusRing} ${on ? 'text-accent-text' : 'text-mute hover:text-fg'}`}
        >
            <span className="truncate">Settings</span>
        </Link>
    );
}

function UserMenu({ on }: { on: boolean }) {
    const page = usePage<SharedProps>();
    const { user } = page.props;
    const path = page.url.split('?')[0];
    if (!user) return null;
    return (
        <Menu
            fit
            trigger={
                <button
                    type="button"
                    className={`flex h-row w-full flex-none cursor-pointer items-center gap-2 border-t border-line px-4 text-left hover:bg-soft data-open:bg-soft ${focusRing}`}
                >
                    <span className={`min-w-0 flex-1 truncate ${on ? 'text-accent-text' : ''}`}>{user.name}</span>
                    <span className="text-meta text-mute">@{user.handle}</span>
                    <ChevronsUpDown size={14} aria-hidden="true" className="flex-none text-mute" />
                </button>
            }
            actions={[
                {
                    label: 'Account',
                    icon: User,
                    current: path.startsWith('/account') || path === '/workspaces',
                    onSelect: () => router.visit('/account'),
                },
                ...(user.admin
                    ? [
                          {
                              label: 'Admin',
                              icon: Server,
                              current: path.startsWith('/admin'),
                              onSelect: () => router.visit('/admin'),
                          },
                      ]
                    : []),
                { label: 'Sign Out', icon: LogOut, separated: true, onSelect: () => router.post('/logout') },
            ]}
        />
    );
}
