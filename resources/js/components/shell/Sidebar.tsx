import { Link, router, usePage } from '@inertiajs/react';
import { Ellipsis, Plus, Search } from 'lucide-react';
import { useState } from 'react';
import { IconColumn } from '@/components/Icon';
import { mod } from '@/components/keys';
import { lastView } from '@/components/lastView';
import { IconButton, Kbd } from '@/components/ui/button';
import { Menu } from '@/components/ui/menu';
import { focusRing, heading } from '@/components/ui/styles';
import type { SharedProps, Shell } from '@/types';
import { openPalette } from './CommandPalette';
import { NewProjectDialog, NewWorkspaceDialog } from './NameDialog';
import { projectSection, type Section } from './sections';
import { edge, here } from './styles';
import { Switchers } from './Switchers';

const away = 'text-mute hover:text-fg';

/**
 * The sidebar of every signed-in page: the person and the workspace, Search,
 * and the workspace's projects with the open one's views. It's the same on a
 * page of a `section`, a level of settings; what the level configures is amber
 * while the page is in it: the workspace's name, the open project's, or the
 * person's initials. Maintainers open the project's settings from its row's menu.
 * Outside a workspace it's the one the user opened last, if any.
 */
export function Sidebar({ section, className = '' }: { section?: Section; className?: string }) {
    const page = usePage<SharedProps & Partial<Shell>>();
    const { workspace, projects = [], current = '', views = [], role } = page.props;
    const path = page.url.split('?')[0];
    const [dialog, setDialog] = useState<'workspace' | 'project' | null>(null);
    const base = workspace ? `/w/${workspace.slug}` : '';
    const level = section?.at;
    // Names line up after the icons once any project has one, and what's under a
    // name moves along with it.
    const icons = projects.some((p) => p.icon);
    return (
        <aside className={`chrome flex w-64 flex-none flex-col border-r border-line ${className}`}>
            <Switchers level={level} onNewWorkspace={() => setDialog('workspace')} />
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
                                  icon: v.icon,
                                  hint: i < 9 ? String(i + 1) : '',
                                  on:
                                      !section &&
                                      (path === `${home}/views/${v.name}` ||
                                          (i === 0 && path === home) ||
                                          v.name === back),
                              }))
                            : [];
                        const lead = links.some((l) => l.icon);
                        const on = open && !section && !links.some((l) => l.on);
                        const settings =
                            workspace && open && role === 'maintainer'
                                ? projectSection({ workspace, current }).links
                                : [];
                        return (
                            <div
                                key={p.key}
                                className={`flex flex-none flex-col ${open ? 'my-1 border-y border-line py-1 first:mt-0 first:border-t-0 first:pt-0' : ''}`}
                            >
                                <div className="group/project relative flex hover:bg-soft">
                                    <Link
                                        href={home}
                                        aria-current={on ? 'page' : undefined}
                                        className={`flex h-row min-w-0 flex-1 items-center gap-2 pl-4 ${settings.length > 0 ? 'pr-11 md:pr-4' : 'pr-4'} ${focusRing} ${open ? 'font-semibold' : ''} ${on || (open && level === 'project') ? here : ''}`}
                                    >
                                        {icons && (
                                            <IconColumn
                                                icon={p.icon}
                                                className={on || (open && level === 'project') ? '' : 'text-mute'}
                                            />
                                        )}
                                        <span className="min-w-0 flex-1 truncate">{p.name}</span>
                                        <span
                                            className={`text-meta font-normal text-mute ${settings.length > 0 ? 'md:group-hover/project:invisible md:group-has-[button:focus-visible]/project:invisible md:group-has-[button[data-open]]/project:invisible' : ''}`}
                                        >
                                            {p.key}
                                        </span>
                                    </Link>
                                    {settings.length > 0 && (
                                        <Menu
                                            trigger={
                                                <IconButton
                                                    label="Project Settings"
                                                    title="Project Settings"
                                                    className="absolute inset-y-0 right-2.75 my-auto opacity-0 group-hover/project:opacity-100 focus-visible:opacity-100 data-open:opacity-100 max-md:opacity-100"
                                                >
                                                    <Ellipsis size={14} aria-hidden="true" />
                                                </IconButton>
                                            }
                                            actions={settings.map((l) => ({
                                                label: l.label,
                                                icon: l.icon,
                                                current: path === l.href,
                                                onSelect: () => router.visit(l.href),
                                            }))}
                                        />
                                    )}
                                </div>
                                {links.map((l) => (
                                    <Link
                                        key={l.href}
                                        href={l.href}
                                        aria-current={l.on ? (inItem ? 'true' : 'page') : undefined}
                                        aria-keyshortcuts={l.hint || undefined}
                                        className={`flex h-row items-center gap-2 pr-4 ${icons ? (lead ? 'pl-9.5' : 'pl-13.5') : lead ? 'pl-4' : 'pl-8'} hover:bg-soft ${focusRing} ${l.on ? here : away}`}
                                    >
                                        {lead && <IconColumn icon={l.icon} className="" />}
                                        <span className="truncate">{l.label}</span>
                                    </Link>
                                ))}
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
