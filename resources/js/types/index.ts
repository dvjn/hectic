export interface UserRef {
    id: number;
    handle: string;
    name: string;
}

export interface WorkItemRef {
    id: number;
    number?: number;
    key: string;
    title: string;
    type?: string;
    /** Its type's icon, where the page can't tell it from the schema. */
    icon?: string;
    // A status label, on the work items pickers offer.
    status?: string;
}

export interface Option {
    name: string;
    label: string;
    icon: string;
}

export interface Field {
    name: string;
    label: string;
    icon: string;
    kind: 'text' | 'number' | 'select' | 'date' | 'list' | 'user' | 'work_item' | 'computed';
    types: string[] | null;
    statuses: string[] | null;
    required: boolean;
    multiline: boolean;
    options: Option[];
    multiple: boolean;
    to: string[] | null;
    // The field that points back from the work items a work item field points to, or ''.
    inverse: string;
    min: number | null;
    max: number | null;
    integer: boolean;
}

export interface Transition {
    name: string;
    label: string;
    icon: string;
    from: string[] | null;
    to: string[] | null;
    ask: string[];
    requires: string[];
}

export interface Workflow {
    name: string;
    initial: string;
    statuses: Option[];
    transitions: Transition[];
}

export interface WorkItemType {
    name: string;
    label: string;
    icon: string;
    children: string[];
    workflow: string;
}

export interface Command {
    name: string;
    icon: string;
    description: string;
    types: string[] | null;
    input: Field | null;
}

export interface Schema {
    key: string;
    name: string;
    types: WorkItemType[];
    workflows: Workflow[];
    fields: Field[];
    commands: Command[];
}

export interface WorkItem {
    id: number;
    number: number;
    key: string;
    title: string;
    description: string | null;
    type: string;
    status: string;
    tags: string[];
    parent?: WorkItemRef | null;
    fields: Record<string, unknown>;
    createdAt: string;
    updatedAt: string;
    statusChangedAt: string;
}

/** An attribute or field on a card, as text or a chip. */
export interface CardEntry {
    name: string;
    chip?: boolean;
    icon?: string;
    label?: boolean;
    lines?: number;
    right?: boolean;
}

/** A line of a card: its entries side by side, or a divider with none. A config without a card has no lines. */
export type CardLine = CardEntry[];

export interface ViewLink {
    name: string;
    label: string;
    icon: string;
    layout: 'board' | 'list' | 'backlog' | 'calendar';
}

export type WorkspaceRole = 'admin' | 'member';
export type ProjectRole = 'viewer' | 'editor' | 'maintainer';

export interface Shell {
    workspace: { name: string; slug: string; role: WorkspaceRole };
    /** The signed-in user's role on the open project. */
    role?: ProjectRole;
    projects: { key: string; name: string; icon: string }[];
    current: string;
    views: ViewLink[];
}

export interface SharedProps {
    name: string;
    user?: UserRef & { admin: boolean };
    /** The first workspaces the user belongs to, for the switcher; `more` says the list goes on. */
    workspaces?: { items: { name: string; slug: string }[]; more: boolean };
    errors: Record<string, string>;
    /** Whether the install has passwords on, for a signed-in user. */
    passwords?: boolean;
    /** Whether Account has a Sign-In page: passwords are on, or the user has SSO or could connect some. */
    signIn?: boolean;
    [key: string]: unknown;
}

/** One page of a list, as the server's paginator sends it. */
export interface Paged<T> {
    data: T[];
    current_page: number;
    last_page: number;
    from: number | null;
    to: number | null;
    total: number;
    prev_page_url: string | null;
    next_page_url: string | null;
}

/** What forms send: plain JSON values. */
export type Json = string | number | boolean | null | Json[] | { [key: string]: Json };
