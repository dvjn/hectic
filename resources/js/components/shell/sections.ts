import { Bot, Box, Braces, Globe, KeyRound, Plug, Server, Settings, User, Users, type LucideIcon } from 'lucide-react';
import type { Shell } from '@/types';

/**
 * One level of settings, and its pages, which the header shows as tabs. The
 * levels nest: Admin is the instance's, Account the person's, Workspace
 * Settings a workspace's and Project Settings a project's. The sidebar marks
 * the level `at` what it configures: the person's initials, the workspace's
 * name, or the project's.
 */
export interface Section {
    label: string;
    icon: LucideIcon;
    at: 'user' | 'workspace' | 'project';
    /** `signIn`: only while the person has a way of signing in to manage. */
    links: { href: string; label: string; icon: LucideIcon; signIn?: boolean }[];
}

export const accountSection: Section = {
    label: 'Account',
    icon: User,
    at: 'user',
    links: [
        { href: '/account', label: 'Profile', icon: User },
        { href: '/account/sign-in', label: 'Sign-In', icon: KeyRound, signIn: true },
        { href: '/account/apps', label: 'Connected Apps', icon: Plug },
        { href: '/workspaces', label: 'Workspaces', icon: Box },
    ],
};

export const adminSection: Section = {
    label: 'Admin',
    icon: Server,
    at: 'user',
    links: [
        { href: '/admin/users', label: 'Users', icon: Users },
        { href: '/admin/workspaces', label: 'Workspaces', icon: Box },
        { href: '/admin/domains', label: 'Domains', icon: Globe },
        { href: '/admin/sign-in', label: 'Sign-In', icon: KeyRound },
        { href: '/admin/agents', label: 'Agents', icon: Bot },
    ],
};

export const workspaceSection = (slug: string): Section => ({
    label: 'Workspace Settings',
    icon: Settings,
    at: 'workspace',
    links: [
        { href: `/w/${slug}/settings`, label: 'General', icon: Settings },
        { href: `/w/${slug}/settings/members`, label: 'Members', icon: Users },
        { href: `/w/${slug}/settings/sso`, label: 'SSO', icon: KeyRound },
    ],
});

/** The project's name is the crumb before it, so the level reads just Settings. */
export const projectSection = ({ workspace, current }: Pick<Shell, 'workspace' | 'current'>): Section => {
    const at = `/w/${workspace.slug}/${current}`;
    return {
        label: 'Settings',
        icon: Settings,
        at: 'project',
        links: [
            { href: `${at}/config`, label: 'Configuration', icon: Braces },
            { href: `${at}/access`, label: 'Access', icon: Users },
        ],
    };
};
