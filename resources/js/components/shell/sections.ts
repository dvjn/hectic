import { Braces, Users, type LucideIcon } from 'lucide-react';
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
    at: 'user' | 'workspace' | 'project';
    /** `signIn`: only while the person has a way of signing in to manage. `icon`: for a level whose pages menus list. */
    links: { href: string; label: string; icon?: LucideIcon; signIn?: boolean }[];
}

export const accountSection: Section = {
    label: 'Account',
    at: 'user',
    links: [
        { href: '/account', label: 'Profile' },
        { href: '/account/sign-in', label: 'Sign-In', signIn: true },
        { href: '/account/apps', label: 'Connected Apps' },
        { href: '/workspaces', label: 'Workspaces' },
    ],
};

export const adminSection: Section = {
    label: 'Admin',
    at: 'user',
    links: [
        { href: '/admin/users', label: 'Users' },
        { href: '/admin/workspaces', label: 'Workspaces' },
        { href: '/admin/domains', label: 'Domains' },
        { href: '/admin/sign-in', label: 'Sign-In' },
        { href: '/admin/agents', label: 'Agents' },
    ],
};

export const workspaceSection = (slug: string): Section => ({
    label: 'Workspace Settings',
    at: 'workspace',
    links: [
        { href: `/w/${slug}/settings`, label: 'General' },
        { href: `/w/${slug}/settings/members`, label: 'Members' },
        { href: `/w/${slug}/settings/sso`, label: 'SSO' },
    ],
});

/** The project's name is the crumb before it, so the level reads just Settings. */
export const projectSection = ({ workspace, current }: Pick<Shell, 'workspace' | 'current'>): Section => {
    const at = `/w/${workspace.slug}/${current}`;
    return {
        label: 'Settings',
        at: 'project',
        links: [
            { href: `${at}/config`, label: 'Configuration', icon: Braces },
            { href: `${at}/access`, label: 'Access', icon: Users },
        ],
    };
};
