import { Link, router, usePage } from '@inertiajs/react';
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@ui-sdk/react/collapsible';
import { Box, ChevronsUpDown, LogOut, Plus, Server, Settings, User, type LucideIcon } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { initials } from '@/components/initials';
import { focusRing } from '@/components/ui/styles';
import type { SharedProps, Shell } from '@/types';
import type { Section } from './sections';
import { here } from './styles';

const trigger = `row-start-1 flex h-bar min-w-0 cursor-pointer items-center border-b text-left hover:bg-soft data-open:bg-soft ${focusRing}`;
// Marked as the tabs are: amber, with a line under it.
const at = (on: boolean) => (on ? 'border-b-accent text-accent-text shadow-under' : 'border-b-line');
const panel = 'raised absolute inset-x-0 top-full max-h-80 overflow-y-auto border-b border-line shadow-popup';
const row = `flex h-row w-full cursor-pointer items-center gap-2 px-4 text-left hover:bg-soft ${focusRing}`;

/**
 * The sidebar's top row: the person, then the workspace. Each opens its list
 * under the row, one at a time, over the rest of the sidebar. Going somewhere,
 * a click elsewhere or Esc closes it. They're marked as two tabs are: the person
 * on Account and Admin (`level` is what a settings page configures), and the
 * workspace on every other page. Only the marked one's list marks a row, and an
 * open list only fills its button.
 */
export function Switchers({ level, onNewWorkspace }: { level?: Section['at']; onNewWorkspace: () => void }) {
    const page = usePage<SharedProps & Partial<Shell>>();
    const { user, workspace } = page.props;
    const { items: workspaces = [], more = false } = page.props.workspaces ?? {};
    const inSettings = level === 'workspace';
    const path = page.url.split('?')[0];
    const onPerson = level === 'user';
    const [open, setOpen] = useState<'account' | 'workspace' | null>(null);
    const root = useRef<HTMLDivElement>(null);
    useEffect(() => router.on('navigate', () => setOpen(null)), []);
    useEffect(() => {
        if (!open) return;
        const onClick = (e: MouseEvent) => {
            if (!root.current?.contains(e.target as Node)) setOpen(null);
        };
        document.addEventListener('click', onClick);
        return () => document.removeEventListener('click', onClick);
    }, [open]);
    const bind = (name: 'account' | 'workspace') => ({
        open: open === name,
        onOpenChange: (next: boolean) => setOpen(next ? name : null),
        className: 'contents',
    });

    return (
        <div
            ref={root}
            className="relative z-30 grid flex-none grid-cols-[auto_minmax(0,1fr)]"
            onKeyDown={(e) => {
                if (e.key !== 'Escape' || !open) return;
                e.preventDefault();
                e.stopPropagation();
                root.current?.querySelector<HTMLElement>('[aria-expanded=true]')?.focus();
                setOpen(null);
            }}
        >
            {user && (
                <Collapsible {...bind('account')}>
                    <CollapsibleTrigger
                        aria-label={`${user.name}, account`}
                        className={`${trigger} w-bar justify-center border-r border-r-line text-meta font-semibold ${at(onPerson)}`}
                    >
                        {initials(user.name)}
                    </CollapsibleTrigger>
                    <CollapsiblePanel className={`${panel} pb-1`}>
                        <div className="mb-1 flex flex-col border-b border-line px-4 py-2">
                            <span className="truncate font-semibold">{user.name}</span>
                            <span className="truncate text-meta text-mute">@{user.handle}</span>
                        </div>
                        <Row
                            label="Account"
                            icon={User}
                            href="/account"
                            on={path.startsWith('/account') || path === '/workspaces'}
                        />
                        {user.admin && <Row label="Admin" icon={Server} href="/admin" on={path.startsWith('/admin')} />}
                        <Row label="Sign Out" icon={LogOut} onSelect={() => router.post('/logout')} />
                    </CollapsiblePanel>
                </Collapsible>
            )}
            <Collapsible {...bind('workspace')}>
                <CollapsibleTrigger className={`${trigger} gap-2 px-4 ${user ? '' : 'col-span-2'} ${at(!onPerson)}`}>
                    <span className={`flex-1 truncate ${workspace ? 'font-semibold' : 'text-mute'}`}>
                        {workspace?.name ?? 'Workspaces'}
                    </span>
                    <ChevronsUpDown size={14} aria-hidden="true" className="flex-none text-mute" />
                </CollapsibleTrigger>
                <CollapsiblePanel className={panel}>
                    {workspaces.length > 0 && (
                        <div className="border-b border-line py-1">
                            {workspaces.map((w) => (
                                <Row
                                    key={w.slug}
                                    label={w.name}
                                    href={`/w/${w.slug}`}
                                    on={w.slug === workspace?.slug && !inSettings && !onPerson}
                                />
                            ))}
                        </div>
                    )}
                    {/* In view while a long list scrolls. */}
                    <div className="raised sticky bottom-0 py-1">
                        {more && <Row label="All Workspaces" icon={Box} href="/workspaces" />}
                        {workspace && workspace.role !== 'member' && (
                            <Row
                                label="Workspace Settings"
                                icon={Settings}
                                href={`/w/${workspace.slug}/settings`}
                                on={inSettings}
                            />
                        )}
                        <Row
                            label="New Workspace"
                            icon={Plus}
                            onSelect={() => {
                                setOpen(null);
                                onNewWorkspace();
                            }}
                        />
                    </div>
                </CollapsiblePanel>
            </Collapsible>
        </div>
    );
}

function Row({
    label,
    icon: Icon,
    href,
    onSelect,
    on = false,
}: {
    label: string;
    icon?: LucideIcon;
    href?: string;
    onSelect?: () => void;
    on?: boolean;
}) {
    const content = (
        <>
            {Icon && <Icon size={14} aria-hidden="true" className={`flex-none ${on ? '' : 'text-mute'}`} />}
            <span className="truncate">{label}</span>
        </>
    );
    return href ? (
        <Link href={href} aria-current={on ? 'true' : undefined} className={`${row} ${on ? here : ''}`}>
            {content}
        </Link>
    ) : (
        <button type="button" onClick={onSelect} className={row}>
            {content}
        </button>
    );
}
