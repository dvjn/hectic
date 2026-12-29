import { Link, usePage } from '@inertiajs/react';
import { Plus, Search } from 'lucide-react';
import { useState } from 'react';
import { mod } from '@/components/keys';
import { lastView } from '@/components/lastView';
import { IconButton, Kbd } from '@/components/ui/button';
import { focusRing, heading } from '@/components/ui/styles';
import type { SharedProps, Shell } from '@/types';
import { openPalette } from './CommandPalette';
import { NewProjectDialog, NewWorkspaceDialog } from './NameDialog';
import type { Section } from './sections';
import { edge, here } from './styles';
import { Switchers } from './Switchers';

const away = 'text-mute hover:text-fg';

/**
 * The sidebar of every signed-in page: the person and the workspace, Search,
 * and the workspace's projects with the open one's views. It's the same on a
 * page of a `section`, a level of settings; the level is one row, amber while
 * the page is in it: Workspace Settings above the projects, Project Settings
 * under the open project's views (maintainers), or the person's initials.
 * Outside a workspace it's the one the user opened last, if any.
 */
export function Sidebar({ section, className = '' }: { section?: Section; className?: string }) {
    const page = usePage<SharedProps & Partial<Shell>>();
    const { workspace, projects = [], current = '', views = [], role } = page.props;
    const path = page.url.split('?')[0];
    const [dialog, setDialog] = useState<'workspace' | 'project' | null>(null);
    const base = workspace ? `/w/${workspace.slug}` : '';
    const level = section?.at;
    return (
        <aside className={`chrome flex w-64 flex-none flex-col border-r border-line ${className}`}>
            <Switchers account={level === 'user'} onNewWorkspace={() => setDialog('workspace')} />
            <div className="flex-none border-b border-line p-2">
                <button
                    type="button"
                    onClick={() => window.dispatchEvent(new Event(openPalette))}
                    className={`flex h-control w-full cursor-pointer items-center gap-2 border border-line-strong bg-bg px-1.75 text-left text-mute hover:text-fg ${focusRing}`}
                >
                    <Search size={14} aria-hidden="true" className="flex-none" />
                    <span className="flex-1">Search</span>
                    <span className="inline-flex max-md:hidden">
                        <Kbd>{mod} K</Kbd>
                    </span>
                </button>
            </div>
            <nav className="flex flex-1 flex-col overflow-y-auto">
                {workspace && workspace.role !== 'member' && (
                    <SettingsLink
                        label="Workspace Settings"
                        href={`${base}/settings`}
                        on={level === 'workspace'}
                        className="h-control border-b border-line px-4"
                    />
                )}
                {workspace && (
                    <div
                        className={`flex h-control flex-none items-center justify-between border-b border-line px-4 ${heading}`}
                    >
                        Projects
                        <IconButton label="New Project" className={edge} onClick={() => setDialog('project')}>
                            <Plus size={14} aria-hidden="true" />
                        </IconButton>
                    </div>
                )}
                <div className="flex flex-none flex-col py-1">
                    {projects.map((p) => {
                        const home = `${base}/${p.key}`;
                        const open = p.key === current;
                        // A work item's page marks the view Esc goes back to.
                        const inItem = open && path.startsWith(`${home}/items/`);
                        const last = inItem ? lastView(home)?.view : undefined;
                        const back = inItem ? (views.find((v) => v.name === last) ?? views[0])?.name : undefined;
                        const links = open
                            ? views.map((v, i) => ({
                                  href: `${home}/views/${v.name}`,
                                  label: v.label,
                                  hint: i < 9 ? String(i + 1) : '',
                                  on:
                                      !section &&
                                      (path === `${home}/views/${v.name}` ||
                                          (i === 0 && path === home) ||
                                          v.name === back),
                              }))
                            : [];
                        const on = open && !section && !links.some((l) => l.on);
                        return (
                            <div
                                key={p.key}
                                className={`flex flex-none flex-col ${open ? 'my-1 border-y border-line py-1 first:mt-0 first:border-t-0 first:pt-0' : ''}`}
                            >
                                <Link
                                    href={home}
                                    aria-current={on ? 'page' : undefined}
                                    className={`flex h-row items-center gap-2 px-4 hover:bg-soft ${focusRing} ${open ? 'font-semibold' : ''} ${on ? here : ''}`}
                                >
                                    <span className="min-w-0 flex-1 truncate">{p.name}</span>
                                    <span className="text-meta font-normal text-mute">{p.key}</span>
                                </Link>
                                {links.map((l) => (
                                    <Link
                                        key={l.href}
                                        href={l.href}
                                        aria-current={l.on ? (inItem ? 'true' : 'page') : undefined}
                                        aria-keyshortcuts={l.hint || undefined}
                                        className={`flex h-row items-center pr-4 pl-8 hover:bg-soft ${focusRing} ${l.on ? here : away}`}
                                    >
                                        <span className="truncate">{l.label}</span>
                                    </Link>
                                ))}
                                {open && role === 'maintainer' && (
                                    <SettingsLink
                                        label="Project Settings"
                                        href={`${home}/config`}
                                        on={level === 'project'}
                                        className="h-row pr-4 pl-8"
                                    />
                                )}
                            </div>
                        );
                    })}
                </div>
            </nav>
            <NewWorkspaceDialog open={dialog === 'workspace'} onClose={() => setDialog(null)} />
            {workspace && (
                <NewProjectDialog
                    open={dialog === 'project'}
                    onClose={() => setDialog(null)}
                    workspace={workspace.slug}
                />
            )}
        </aside>
    );
}

/** A level of settings as one row; its pages are the tabs in the header. */
function SettingsLink({ label, href, on, className }: { label: string; href: string; on: boolean; className: string }) {
    return (
        <Link
            href={href}
            aria-current={on ? 'page' : undefined}
            className={`flex flex-none items-center hover:bg-soft ${className} ${focusRing} ${on ? here : away}`}
        >
            <span className="truncate">{label}</span>
        </Link>
    );
}
