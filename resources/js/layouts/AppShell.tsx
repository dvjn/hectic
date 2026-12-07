import { ChevronDown, ChevronsUpDown, Plus, Settings } from 'lucide-react';
import { Link, router, usePage } from '@inertiajs/react';
import { useState, type ReactNode } from 'react';
import { Button, IconButton, Kbd } from '@/components/ui/button';
import { Modal } from '@/components/ui/dialog';
import { Field, TextInput } from '@/components/ui/field';
import { Menu, type MenuAction } from '@/components/ui/menu';
import { focusRing } from '@/components/ui/styles';
import { Toaster } from '@/components/ui/toast';
import type { SharedProps, Shell } from '@/types';

/**
 * The page frame. The breadcrumb reads project / view / title; each crumb with
 * a menu opens it: projects and Configure Project, the views, `titleMenu`.
 */
export function AppShell({
    shell,
    view,
    trail = [],
    title,
    titleMenu,
    notice,
    actions,
    keys = [],
    children,
}: {
    shell: Shell;
    view?: string;
    /** Crumbs between the project and the title, such as a work item's parent. */
    trail?: { label: string; href: string; menu?: MenuAction[] }[];
    title?: string;
    titleMenu?: MenuAction[];
    /** A strip under the header that stays put while the page scrolls. */
    notice?: ReactNode;
    actions?: ReactNode;
    keys?: [string, string][];
    children: ReactNode;
}) {
    const page = usePage<SharedProps>();
    const { user, workspaces = [] } = page.props;
    const path = page.url.split('?')[0];
    const [dialog, setDialog] = useState<'workspace' | 'project' | null>(null);
    const base = `/w/${shell.workspace.slug}`;
    const project = shell.projects.find((p) => p.key === shell.current);
    const at = `${base}/${shell.current}`;
    const viewLink = shell.views.find((v) => v.name === view);
    const footer: [string, string][] = project ? [...keys, ['P', 'projects']] : keys;

    return (
        <div className="flex h-screen">
            <aside className="flex w-64 flex-none flex-col border-r border-line">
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
                            <span className="truncate font-semibold">{shell.workspace.name}</span>
                            <ChevronsUpDown size={14} aria-hidden="true" className="flex-none text-mute" />
                        </button>
                    }
                    actions={[
                        ...workspaces.map((w) => ({
                            label: w.name,
                            current: w.slug === shell.workspace.slug,
                            onSelect: () => router.visit(`/w/${w.slug}`),
                        })),
                        { label: 'New Workspace', icon: Plus, separated: true, onSelect: () => setDialog('workspace') },
                    ]}
                />
                <nav className="flex flex-1 flex-col overflow-y-auto py-2">
                    <div className="flex h-row flex-none items-center justify-between mb-1 pr-3 pl-4 text-meta tracking-wider text-mute uppercase">
                        Projects
                        <IconButton label="New Project" onClick={() => setDialog('project')}>
                            <Plus size={14} aria-hidden="true" />
                        </IconButton>
                    </div>
                    {shell.projects.map((p) => {
                        const at = `${base}/${p.key}`;
                        const open = p.key === shell.current;
                        const links = open
                            ? shell.views.map((v, i) => ({
                                  href: `${at}/views/${v.name}`,
                                  label: v.label,
                                  hint: i < 9 ? String(i + 1) : '',
                                  on: path === `${at}/views/${v.name}` || (i === 0 && path === at),
                              }))
                            : [];
                        const here = open && !links.some((l) => l.on);
                        return (
                            <div key={p.key} className="flex flex-none flex-col">
                                <Link
                                    href={at}
                                    aria-current={here ? 'page' : undefined}
                                    className={`flex h-row items-center gap-2 pr-4 pl-4 font-semibold hover:bg-soft ${focusRing} ${here ? 'text-accent-text' : open ? '' : 'text-mute hover:text-fg'}`}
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
                            </div>
                        );
                    })}
                </nav>
                {user && (
                    <div className="flex h-control flex-none items-center gap-2 border-t border-line px-4">
                        <span className="flex-1 truncate">{user.name}</span>
                        <span className="text-meta text-mute">@{user.handle}</span>
                    </div>
                )}
            </aside>

            <main className="flex min-w-0 flex-1 flex-col">
                <header className="flex h-bar flex-none items-center gap-3 border-b border-line px-4">
                    <nav aria-label="Breadcrumb" className="-ml-1 flex min-w-0 items-center gap-1">
                        {project && (
                            <Crumb
                                label={project.name}
                                shortcut="p"
                                actions={[
                                    ...shell.projects.map((p) => ({
                                        label: p.name,
                                        current: p.key === shell.current,
                                        onSelect: () => router.visit(`${base}/${p.key}`),
                                    })),
                                    {
                                        label: 'Configure Project',
                                        icon: Settings,
                                        separated: true,
                                        current: path === `${at}/config`,
                                        onSelect: () => router.visit(`${at}/config`),
                                    },
                                ]}
                            />
                        )}
                        {viewLink && (
                            <>
                                <span className="text-mute">/</span>
                                <Crumb
                                    label={viewLink.label}
                                    strong={!title}
                                    actions={shell.views.map((v, i) => ({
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
                                    <Link
                                        href={c.href}
                                        className={`px-1 whitespace-nowrap text-mute hover:bg-soft hover:text-fg ${focusRing}`}
                                    >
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

            <NameDialog
                open={dialog === 'workspace'}
                onClose={() => setDialog(null)}
                title="New Workspace"
                action="/workspaces"
                fields={[['name', 'Name']]}
            />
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

function NameDialog({
    open,
    onClose,
    title,
    action,
    fields,
    note,
}: {
    open: boolean;
    onClose: () => void;
    title: string;
    action: string;
    fields: [string, string][];
    note?: string;
}) {
    const [values, setValues] = useState<Record<string, string>>({});
    const [errors, setErrors] = useState<Record<string, string>>({});
    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        router.post(action, values, {
            onError: setErrors,
            onSuccess: () => {
                setValues({});
                setErrors({});
                onClose();
            },
        });
    };
    return (
        <Modal open={open} onOpenChange={(o) => !o && onClose()} title={title}>
            <form onSubmit={submit} className="flex flex-col gap-3">
                {fields.map(([name, label], i) => (
                    <Field key={name} label={label} error={errors[name]}>
                        <TextInput
                            data-autofocus={i === 0 || undefined}
                            value={values[name] ?? ''}
                            onChange={(e) => setValues({ ...values, [name]: e.target.value })}
                        />
                    </Field>
                ))}
                {note && <p className="text-mute">{note}</p>}
                <div className="flex justify-end">
                    <Button type="submit" variant="primary" hint="↵">
                        Create
                    </Button>
                </div>
            </form>
        </Modal>
    );
}
