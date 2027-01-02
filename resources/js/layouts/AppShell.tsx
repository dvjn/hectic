import { Drawer, DrawerBackdrop, DrawerContent, DrawerTitle, DrawerTrigger } from '@ui-sdk/react/drawer';
import { Box, ChevronDown, LayoutList, Menu as MenuIcon, Server, Settings, User } from 'lucide-react';
import { Head, Link, router, usePage } from '@inertiajs/react';
import { useEffect, useState, type ReactNode } from 'react';
import { CommandPalette, openPalette, type PaletteGroup } from '@/components/shell/CommandPalette';
import { projectSection, type Section } from '@/components/shell/sections';
import { Sidebar } from '@/components/shell/Sidebar';
import { mod } from '@/components/keys';
import { Kbd } from '@/components/ui/button';
import { Icon, type IconSource } from '@/components/Icon';
import { Menu, type MenuAction } from '@/components/ui/menu';
import { buttonRing, focusRing } from '@/components/ui/styles';
import { Toaster } from '@/components/ui/toast';
import { WorkItemCard, WorkItemPreview } from '@/components/WorkItemLink';
import type { SharedProps, Shell, WorkItemRef } from '@/types';

/**
 * The frame of every signed-in page: the sidebar, the breadcrumb and the
 * footer's keys. The breadcrumb reads project / view / title, where each
 * crumb with a menu opens it: projects and the open one's settings, the views,
 * `titleMenu`. A page of a `section`, one level of settings, takes the level
 * as its title, and gets the level's pages as tabs under the header. Below
 * `md` the sidebar is a drawer, opened from the header, and the header wraps
 * its actions under the breadcrumb. Ctrl+K (⌘K) opens the command palette:
 * the page's `commands`, then the project's views, the workspace's projects
 * and the settings levels the person can open.
 */
export function AppShell({
    section,
    view,
    trail = [],
    title: pageTitle,
    titleIcon,
    tab,
    titleMenu,
    notice,
    actions,
    keys = [],
    commands = [],
    children,
}: {
    section?: Section;
    view?: string;
    /** Crumbs between the project and the title, such as a work item's parent. */
    trail?: { label: string; icon?: IconSource; href: string; menu?: MenuAction[]; item?: WorkItemRef }[];
    title?: string;
    /** The title's icon in the breadcrumb. */
    titleIcon?: IconSource;
    /** The browser tab's name for the page, when the title alone says too little. */
    tab?: string;
    titleMenu?: MenuAction[];
    /** A strip under the header that stays put while the page scrolls. */
    notice?: ReactNode;
    actions?: ReactNode;
    keys?: [string, string][];
    /** What the page can do, first in the command palette. */
    commands?: PaletteGroup[];
    children: ReactNode;
}) {
    const page = usePage<SharedProps & Partial<Shell>>();
    const path = page.url.split('?')[0];
    const title = section?.label ?? pageTitle;
    const { workspace, projects = [], current = '', views = [], role } = page.props;
    const base = workspace ? `/w/${workspace.slug}` : '';
    const project = projects.find((p) => p.key === current);
    const at = `${base}/${current}`;
    const settings =
        workspace && project && role === 'maintainer'
            ? projectSection({ workspace, current }).links.map((l) => ({
                  label: l.label,
                  icon: l.icon,
                  onSelect: () => router.visit(l.href),
              }))
            : [];
    const viewLink = views.find((v) => v.name === view);
    const footer: [string, string][] = [
        ...keys,
        ...(project ? [['P', 'projects'] as [string, string]] : []),
        [`${mod} K`, 'commands'],
    ];
    const [palette, setPalette] = useState(false);
    useEffect(() => {
        const onKey = (e: KeyboardEvent) => {
            if (e.key.toLowerCase() !== 'k' || !(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return;
            e.preventDefault();
            setPalette((open) => !open);
        };
        const onOpen = () => setPalette(true);
        window.addEventListener('keydown', onKey);
        window.addEventListener(openPalette, onOpen);
        return () => {
            window.removeEventListener('keydown', onKey);
            window.removeEventListener(openPalette, onOpen);
        };
    }, []);
    const { user } = page.props;
    const goTo = [
        ...(workspace && workspace.role !== 'member'
            ? [{ label: 'Workspace Settings', icon: Settings, onSelect: () => router.visit(`${base}/settings`) }]
            : []),
        ...settings.map((s) => ({ ...s, keywords: ['project settings'] })),
        ...(user ? [{ label: 'Account', icon: User, onSelect: () => router.visit('/account') }] : []),
        ...(user?.admin ? [{ label: 'Admin', icon: Server, onSelect: () => router.visit('/admin/users') }] : []),
    ];
    const paletteGroups: PaletteGroup[] = [
        ...commands,
        {
            label: 'Views',
            items: views.map((v) => ({
                label: v.label,
                icon: v.icon || LayoutList,
                keywords: [v.name],
                onSelect: () => router.visit(`${at}/views/${v.name}`),
            })),
        },
        {
            label: 'Projects',
            items: projects.map((p) => ({
                label: p.name,
                icon: p.icon || Box,
                keywords: [p.key],
                onSelect: () => router.visit(`${base}/${p.key}`),
            })),
        },
        { label: 'Go To', items: goTo },
    ].filter((g) => g.items.length > 0);
    const tabTitle = [
        section?.links.find((l) => l.href === path)?.label,
        tab ?? title ?? viewLink?.label,
        project?.name,
        'Hectic',
    ];
    const crumb = `min-w-0 truncate px-1 whitespace-nowrap text-mute hover:bg-soft hover:text-fg ${focusRing}`;

    return (
        <div className="flex h-dvh">
            <Head title={[...new Set(tabTitle.filter(Boolean))].join(' · ')} />
            <Sidebar section={section} className="max-md:hidden" />

            <main className="flex min-w-0 flex-1 flex-col">
                <header className="flex chrome min-h-bar flex-none flex-wrap items-center gap-x-3 gap-y-2 border-b border-line py-1.75 pr-2 pl-4 md:h-bar md:flex-nowrap md:py-0">
                    <SidebarDrawer section={section} />
                    <nav aria-label="Breadcrumb" className="-ml-1 flex min-w-0 flex-1 items-center gap-1">
                        {project && (
                            <Crumb
                                label={project.name}
                                icon={project.icon}
                                shortcut="p"
                                actions={[
                                    ...projects.map((p) => ({
                                        label: p.name,
                                        icon: p.icon,
                                        current: p.key === current,
                                        onSelect: () => router.visit(`${base}/${p.key}`),
                                    })),
                                    ...settings.map((s, i) => ({ ...s, separated: i === 0 })),
                                ]}
                            />
                        )}
                        {viewLink && (
                            <>
                                <span className="flex-none text-mute">/</span>
                                <Crumb
                                    label={viewLink.label}
                                    icon={viewLink.icon}
                                    strong={!title}
                                    actions={views.map((v, i) => ({
                                        label: v.label,
                                        icon: v.icon,
                                        hint: i < 9 ? String(i + 1) : undefined,
                                        current: v.name === view,
                                        onSelect: () => router.visit(`${at}/views/${v.name}`),
                                    }))}
                                />
                            </>
                        )}
                        {trail.map((c) => (
                            <span key={c.href} className="flex min-w-0 shrink-4 items-center gap-1">
                                <span className="flex-none text-mute">/</span>
                                {c.menu ? (
                                    <Crumb label={c.label} icon={c.icon} actions={c.menu} item={c.item} />
                                ) : (
                                    <Link href={c.href} className={crumb}>
                                        {c.label}
                                    </Link>
                                )}
                            </span>
                        ))}
                        {title && (
                            <>
                                {project && <span className="flex-none text-mute">/</span>}
                                {titleMenu ? (
                                    <Crumb label={title} icon={titleIcon} strong actions={titleMenu} />
                                ) : (
                                    <h1 className="flex min-w-0 items-center gap-1.5 px-1 font-semibold">
                                        <Icon icon={titleIcon ?? section?.icon} className="text-mute" />
                                        <span className="truncate">{title}</span>
                                    </h1>
                                )}
                            </>
                        )}
                    </nav>
                    {actions && (
                        <div className="ml-auto flex flex-wrap items-center justify-end gap-x-3 gap-y-2">{actions}</div>
                    )}
                </header>
                {section && (
                    <nav
                        aria-label={section.label}
                        className="flex h-control flex-none items-stretch overflow-x-auto border-b border-line px-2 [scrollbar-width:none]"
                    >
                        {section.links
                            .filter((l) => !l.signIn || page.props.signIn !== false)
                            .map((l) => (
                                <Link
                                    key={l.href}
                                    href={l.href}
                                    aria-current={path === l.href ? 'page' : undefined}
                                    className={`flex flex-none items-center gap-2 border-y-2 whitespace-nowrap border-t-transparent px-2 hover:bg-soft ${focusRing} ${path === l.href ? 'border-b-accent text-accent-text' : 'border-b-transparent text-mute hover:text-fg'}`}
                                >
                                    <Icon icon={l.icon} />
                                    {l.label}
                                </Link>
                            ))}
                    </nav>
                )}
                {notice}
                <Scroller>{children}</Scroller>
                <footer className="flex chrome h-row flex-none max-md:hidden items-center gap-4 border-t border-line px-4 text-meta text-mute">
                    {footer.map(([k, label]) => (
                        <span key={k} className="flex items-center gap-1.5">
                            <Kbd>{k}</Kbd>
                            {label}
                        </span>
                    ))}
                </footer>
            </main>
            <CommandPalette
                open={palette}
                onOpenChange={setPalette}
                groups={paletteGroups}
                items={project ? `${at}/items` : undefined}
            />
            {project && <WorkItemCard />}
            <Toaster />
        </div>
    );
}

// The sidebar below `md`: a drawer from the left, closed again by any visit.
function SidebarDrawer({ section }: { section?: Section }) {
    const [open, setOpen] = useState(false);
    useEffect(() => router.on('navigate', () => setOpen(false)), []);
    return (
        <Drawer side="left" open={open} onOpenChange={(next) => setOpen(next)}>
            <DrawerTrigger
                aria-label="Sidebar"
                className={`-ml-2.25 inline-flex size-control flex-none cursor-pointer items-center justify-center text-mute hover:bg-soft hover:text-fg md:hidden ${buttonRing}`}
            >
                <MenuIcon size={14} aria-hidden="true" />
            </DrawerTrigger>
            <DrawerBackdrop className="bg-black/45" />
            <DrawerContent className="h-full w-80 max-w-[calc(100vw-3rem)] text-fg [--spacing-row:2.25rem] shadow-dialog">
                <DrawerTitle className="sr-only">Sidebar</DrawerTitle>
                <Sidebar section={section} className="h-full w-full" />
            </DrawerContent>
        </Drawer>
    );
}

// Scrolls the page; a line on the left marks content scrolled out of view.
// Below `md` it snaps sideways to whatever marks itself `snap-start`, such as a board's columns.
function Scroller({ children }: { children: ReactNode }) {
    const [scrolled, setScrolled] = useState(false);
    return (
        <div className="relative min-h-0 flex-1">
            <div
                scroll-region=""
                onScroll={(e) => setScrolled(e.currentTarget.scrollLeft > 0)}
                className="absolute inset-0 overflow-auto max-md:snap-x max-md:snap-mandatory"
            >
                {children}
            </div>
            {scrolled && <div className="pointer-events-none absolute inset-y-0 left-0 z-20 w-px bg-line" />}
        </div>
    );
}

function Crumb({
    label,
    icon,
    actions,
    strong = false,
    shortcut,
    item,
}: {
    label: string;
    icon?: IconSource;
    actions: MenuAction[];
    strong?: boolean;
    shortcut?: string;
    /** The work item it names, previewed on hover. */
    item?: WorkItemRef;
}) {
    const button = (
        <button
            type="button"
            className={`flex h-row min-w-0 cursor-pointer items-center gap-1.5 px-1 whitespace-nowrap hover:bg-soft data-open:bg-soft ${focusRing} ${strong ? 'font-semibold' : 'shrink-4 text-mute hover:text-fg data-open:text-fg'}`}
        >
            <Icon icon={icon} className={`text-mute ${strong ? '' : 'max-md:hidden'}`} />
            <span className="truncate">{label}</span>
            <ChevronDown size={14} aria-hidden="true" className="flex-none text-mute" />
        </button>
    );
    const menu = (
        <Menu
            shortcut={shortcut}
            actions={actions}
            trigger={item ? <WorkItemPreview item={item} render={button} /> : button}
        />
    );
    return strong ? <h1 className="min-w-0">{menu}</h1> : menu;
}
