export interface UserRef {
    id: number;
    handle: string;
    name: string;
}

export interface TaskRef {
    id: number;
    number?: number;
    key: string;
    title: string;
    type?: string;
    // A status label, on the targets task fields pick from.
    status?: string;
}

export interface Option {
    name: string;
    label: string;
}

export interface Field {
    name: string;
    label: string;
    kind: 'text' | 'number' | 'select' | 'date' | 'list' | 'user' | 'task' | 'computed';
    types: string[] | null;
    statuses: string[] | null;
    required: boolean;
    multiline: boolean;
    options: Option[];
    multiple: boolean;
    to: string[] | null;
    min: number | null;
    max: number | null;
    integer: boolean;
}

export interface Transition {
    name: string;
    label: string;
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

export interface TaskType {
    name: string;
    label: string;
    icon: string;
    children: string[];
    workflow: string;
}

export interface Command {
    name: string;
    types: string[] | null;
    input: Field | null;
}

export interface Schema {
    key: string;
    name: string;
    types: TaskType[];
    workflows: Workflow[];
    fields: Field[];
    commands: Command[];
}

export interface Task {
    id: number;
    number: number;
    key: string;
    title: string;
    description: string | null;
    type: string;
    status: string;
    tags: string[];
    parent?: TaskRef | null;
    fields: Record<string, unknown>;
    createdAt: string;
    updatedAt: string;
    statusChangedAt: string;
}

export interface ViewLink {
    name: string;
    label: string;
    layout: 'board' | 'list' | 'backlog';
}

export interface Shell {
    workspace: { name: string; slug: string };
    projects: { key: string; name: string }[];
    current: string;
    views: ViewLink[];
    targets: TaskRef[];
    // Per task field with a choices query: the task ids its picker offers.
    choices: Record<string, number[]>;
}

export interface SharedProps {
    name: string;
    user?: { name: string; handle: string };
    workspaces?: { name: string; slug: string }[];
    errors: Record<string, string>;
    [key: string]: unknown;
}

/** What forms send: plain JSON values. */
export type Json = string | number | boolean | null | Json[] | { [key: string]: Json };
