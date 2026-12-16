import { ChevronDown, Settings } from 'lucide-react';
import { Link, router, usePage } from '@inertiajs/react';
import { useState, type ReactNode } from 'react';
import type { Section } from '@/components/shell/sections';
import { Sidebar } from '@/components/shell/Sidebar';
import { Kbd } from '@/components/ui/button';
import { Menu, type MenuAction } from '@/components/ui/menu';
import { focusRing } from '@/components/ui/styles';
import { Toaster } from '@/components/ui/toast';
import type { SharedProps, Shell } from '@/types';

/**
 * The frame of every signed-in page: the sidebar, the breadcrumb and the
 * footer's keys. The breadcrumb reads project / view / title, where each
 * crumb with a menu opens it: projects and Project Settings, the views,
 * `titleMenu`. A page of a `section`, one level of settings, takes the level
 * as its title, and gets the level's pages as tabs under the header; a view
 * passes its filters as `tabs`.
 */
export function AppShell({
    section,
    view,
    trail = [],
    title: pageTitle,
    titleMenu,
    tabs,
    notice,
    actions,
    keys = [],
    children,
}: {
    section?: Section;
    view?: string;
    /** Crumbs between the project and the title, such as a work item's parent. */
    trail?: { label: string; href: string; menu?: MenuAction[] }[];
    title?: string;
    titleMenu?: MenuAction[];
    /** Links under the header, the current one marked. */
    tabs?: { label: string; href: string; current: boolean }[];
    /** A strip under the header that stays put while the page scrolls. */
    notice?: ReactNode;
    actions?: ReactNode;
    keys?: [string, string][];
    children: ReactNode;
}) {
    const page = usePage<SharedProps & Partial<Shell>>();
    const path = page.url.split('?')[0];
    const title = section?.label ?? pageTitle;
    const strip = section
        ? section.links.map((l) => ({ label: l.label, href: l.href, current: path === l.href }))
        : tabs;
    const { workspace, projects = [], current = '', views = [], role } = page.props;
    const base = workspace ? `/w/${workspace.slug}` : '';
    const project = projects.find((p) => p.key === current);
    const at = `${base}/${current}`;
    const viewLink = views.find((v) => v.name === view);
    const footer: [string, string][] = project ? [...keys, ['P', 'projects']] : keys;
    const crumb = `px-1 whitespace-nowrap text-mute hover:bg-soft hover:text-fg ${focusRing}`;

    return (
        <div className="flex h-screen">
            <Sidebar section={section} />

            <main className="flex min-w-0 flex-1 flex-col">
                <header className="flex h-bar flex-none items-center gap-3 border-b border-line px-4">
                    <nav aria-label="Breadcrumb" className="-ml-1 flex min-w-0 items-center gap-1">
                        {project && (
                            <Crumb
                                label={project.name}
                                shortcut="p"
                                actions={[
                                    ...projects.map((p) => ({
                                        label: p.name,
                                        current: p.key === current,
                                        onSelect: () => router.visit(`${base}/${p.key}`),
                                    })),
                                    ...(role === 'maintainer'
                                        ? [
                                              {
                                                  label: 'Project Settings',
                                                  icon: Settings,
                                                  separated: true,
                                                  onSelect: () => router.visit(`${at}/config`),
                                              },
                                          ]
                                        : []),
                                ]}
                            />
                        )}
                        {viewLink && (
                            <>
                                <span className="text-mute">/</span>
                                <Crumb
                                    label={viewLink.label}
                                    strong={!title}
                                    actions={views.map((v, i) => ({
                                        label: v.label,
                                        hint: i < 9 ? String(i + 1) : undefined,
                                        current: v.name === view,
                                        onSelect: () => router.visit(`${at}/views/${v.name}`),
                                    }))}
                                />
                            </>
                        )}
                        {trail.map((c) => (
                            <span key={c.href} className="flex items-center gap-1">
                                <span className="text-mute">/</span>
                                {c.menu ? (
                                    <Crumb label={c.label} actions={c.menu} />
                                ) : (
                                    <Link href={c.href} className={crumb}>
                                        {c.label}
                                    </Link>
                                )}
                            </span>
                        ))}
                        {title && (
                            <>
                                {project && <span className="text-mute">/</span>}
                                {titleMenu ? (
                                    <Crumb label={title} strong actions={titleMenu} />
                                ) : (
                                    <h1 className="truncate px-1 font-semibold">{title}</h1>
                                )}
                            </>
                        )}
                    </nav>
                    <span className="flex-1" />
                    {actions}
                </header>
                {strip && (
                    <nav
                        aria-label={section?.label ?? 'Filters'}
                        className="flex h-control flex-none items-stretch border-b border-line px-2"
                    >
                        {strip.map((l) => (
                            <Link
                                key={l.href}
                                href={l.href}
                                aria-current={l.current ? 'page' : undefined}
                                className={`flex items-center border-y-2 border-t-transparent px-2 hover:bg-soft ${focusRing} ${l.current ? 'border-b-accent text-accent-text' : 'border-b-transparent text-mute hover:text-fg'}`}
                            >
                                {l.label}
                            </Link>
                        ))}
                    </nav>
                )}
                {notice}
                <Scroller>{children}</Scroller>
                <footer className="flex h-row flex-none items-center gap-4 border-t border-line px-4 text-meta text-mute">
                    {footer.map(([k, label]) => (
                        <span key={k} className="flex items-center gap-1.5">
                            <Kbd>{k}</Kbd>
                            {label}
                        </span>
                    ))}
                </footer>
            </main>
            <Toaster />
        </div>
    );
}

// Scrolls the page; a line on the left marks content scrolled out of view.
function Scroller({ children }: { children: ReactNode }) {
    const [scrolled, setScrolled] = useState(false);
    return (
        <div className="relative min-h-0 flex-1">
            <div
                onScroll={(e) => setScrolled(e.currentTarget.scrollLeft > 0)}
                className="absolute inset-0 overflow-auto"
            >
                {children}
            </div>
            {scrolled && <div className="pointer-events-none absolute inset-y-0 left-0 z-20 w-px bg-line" />}
        </div>
    );
}

function Crumb({
    label,
    actions,
    strong = false,
    shortcut,
}: {
    label: string;
    actions: MenuAction[];
    strong?: boolean;
    shortcut?: string;
}) {
    const button = (
        <Menu
            shortcut={shortcut}
            actions={actions}
            trigger={
                <button
                    type="button"
                    className={`flex h-row min-w-0 cursor-pointer items-center gap-1.5 px-1 whitespace-nowrap hover:bg-soft data-open:bg-soft ${focusRing} ${strong ? 'font-semibold' : 'text-mute hover:text-fg data-open:text-fg'}`}
                >
                    <span className="truncate">{label}</span>
                    <ChevronDown size={14} aria-hidden="true" className="flex-none text-mute" />
                </button>
            }
        />
    );
    return strong ? <h1 className="min-w-0">{button}</h1> : button;
}
