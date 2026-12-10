import type { Shell } from '@/types';

/**
 * One level of settings, and its pages, which the header shows as tabs. The
 * levels nest: Admin is the instance's, Account the person's and Project
 * Settings a project's. The sidebar marks the level `at` what it configures:
 * the user row, or the Settings row of the project.
 */
export interface Section {
    label: string;
    at: 'user' | 'project';
    links: { href: string; label: string }[];
}

export const accountSection: Section = {
    label: 'Account',
    at: 'user',
    links: [
        { href: '/account', label: 'Profile' },
        { href: '/account/password', label: 'Password' },
        { href: '/workspaces', label: 'Workspaces' },
    ],
};

export const adminSection: Section = {
    label: 'Admin',
    at: 'user',
    links: [
        { href: '/admin/users', label: 'Users' },
        { href: '/admin/sso', label: 'SSO' },
    ],
};

/** The project's name is the crumb before it, so the level reads just Settings. */
export const projectSection = ({ workspace, current }: Shell): Section => {
    const at = `/w/${workspace.slug}/${current}`;
    return {
        label: 'Settings',
        at: 'project',
        links: [{ href: `${at}/config`, label: 'Configuration' }],
    };
};
