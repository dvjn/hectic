import { CalendarClock, CalendarPlus, CalendarSync, CircleDotDashed, CornerLeftUp, Shapes, Tag } from 'lucide-react';
import type { IconSource } from '@/components/Icon';
import type { Field, Schema, WorkItem, Transition, Workflow } from '@/types';

export function workflowFor(schema: Schema, type: string): Workflow | undefined {
    const t = schema.types.find((x) => x.name === type);
    return schema.workflows.find((w) => w.name === (t?.workflow ?? 'default'));
}

/** The fields a work item of the type has in the status, required ones first. */
export function fieldsFor(schema: Schema, type: string, status: string): Field[] {
    const fields = schema.fields.filter(
        (f) => (f.types === null || f.types.includes(type)) && (f.statuses === null || f.statuses.includes(status)),
    );
    return [...fields.filter((f) => f.required), ...fields.filter((f) => !f.required)];
}

const statusOf = (schema: Schema, type: string, status: string) =>
    workflowFor(schema, type)?.statuses.find((s) => s.name === status);

export const statusLabel = (schema: Schema, type: string, status: string) =>
    statusOf(schema, type, status)?.label ?? status;

export const statusIcon = (schema: Schema, type: string, status: string) => statusOf(schema, type, status)?.icon ?? '';

export function typeLabel(schema: Schema, type: string): string {
    return schema.types.find((t) => t.name === type)?.label ?? type;
}

export const typeIcon = (schema: Schema, type: string) => schema.types.find((t) => t.name === type)?.icon ?? '';

// What every work item has besides its fields, which a config can't name icons for.
const attributeIcons: Record<string, IconSource> = {
    status: CircleDotDashed,
    type: Shapes,
    tags: Tag,
    parent: CornerLeftUp,
    created_at: CalendarPlus,
    updated_at: CalendarClock,
    status_changed_at: CalendarSync,
};

/**
 * The icon by the name of a field or one of the app's own attributes: '' when it
 * has none, and undefined in a project whose config gives no field one, where
 * the attributes go without theirs too.
 */
export function fieldIcon(schema: Schema, name: string): IconSource | undefined {
    if (!schema.fields.some((f) => f.icon)) return undefined;
    return attributeIcons[name] ?? schema.fields.find((f) => f.name === name)?.icon ?? '';
}

function allows(list: string[] | null, s: string): boolean {
    return list === null || list.includes(s);
}

/** Transitions that move a work item from its status to `to`, in the order the workflow lists them. */
export function transitionsTo(workflow: Workflow, from: string, to: string): Transition[] {
    if (from === to || !workflow.statuses.some((s) => s.name === to)) {
        return [];
    }
    return workflow.transitions.filter((t) => allows(t.from, from) && allows(t.to, to));
}

/** Named transitions available from a status, each with the status it leads to. */
export function actionsFrom(workflow: Workflow, from: string): { transition: Transition; to: string }[] {
    const out: { transition: Transition; to: string }[] = [];
    for (const t of workflow.transitions) {
        if (!t.name || !allows(t.from, from)) {
            continue;
        }
        for (const s of workflow.statuses) {
            if (s.name !== from && allows(t.to, s.name)) {
                out.push({ transition: t, to: s.name });
            }
        }
    }
    return out;
}

/** What a move's form must show: what it asks for, then anything it requires that is still empty. */
export function moveForm(t: Transition, item: WorkItem): string[] {
    const empty = (name: string) => {
        if (name === 'comment') return true;
        if (name === 'description') return !item.description;
        if (name === 'tags') return item.tags.length === 0;
        const v = item.fields[name];
        return v === undefined || v === null || (Array.isArray(v) && v.length === 0);
    };
    const names = [...t.ask];
    for (const r of t.requires) {
        if (!names.includes(r) && empty(r)) names.push(r);
    }
    return names;
}
