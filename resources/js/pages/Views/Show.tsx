import { router } from '@inertiajs/react';
import { useEffect, useMemo, useState } from 'react';
import { useCan } from '@/components/access';
import { ReadOnly } from '@/components/ReadOnly';
import { AppShell } from '@/layouts/AppShell';

import { moveForm, statusLabel, transitionsTo, typeLabel, workflowFor } from '@/components/schema';
import { MoveDialog, NewWorkItemDialog, type NewWorkItemDraft, type PendingMove } from '@/components/WorkItemDialogs';

import { useKeys } from '@/components/keys';
import { rememberView } from '@/components/lastView';
import { Button } from '@/components/ui/button';

import { toast } from '@/components/ui/toast';
import type { Json, Schema, Shell, WorkItem } from '@/types';
import {
    type Drop,
    type Way,
    type Plan,
    choices,
    type Board,
    type Create,
    type Section,
    type Paging,
} from '@/components/views/shared';
import { BoardView, DropDialog } from '@/components/views/Board';
import { ListView } from '@/components/views/List';
import { MoreRows } from '@/components/views/MoreRows';
import { SectionsView } from '@/components/views/Sections';

interface Props extends Shell {
    view: {
        name: string;
        label: string;
        layout: 'board' | 'list' | 'backlog';
        show: string[] | null;
        sectionShow?: string[] | null;
        new: string[];
        filters?: { name: string; label: string }[];
        filter?: string;
    };
    schema: Schema;
    items: WorkItem[];
    board?: Board;
    sections?: Section[];
    paging?: Paging;
}

export default function Show({ view, schema, items, board, sections, paging, ...shell }: Props) {
    const base = `/w/${shell.workspace.slug}/${schema.key}`;
    const [creating, setCreating] = useState<NewWorkItemDraft | null>(null);
    const [pending, setPending] = useState<PendingMove | null>(null);
    const [choosing, setChoosing] = useState<{ item: WorkItem; plan: Plan } | null>(null);
    // Work items the page shows, to show prefilled ids in the New dialog by.
    const refs = useMemo(
        () =>
            [...items, ...(sections ?? []).flatMap((x) => (x.item ? [x.item] : []))].map((t) => ({
                id: t.id,
                key: t.key,
                title: t.title,
                type: t.type,
            })),
        [items, sections],
    );
    // The people its groups stand for, to show a prefilled person in the New dialog by.
    const people = useMemo(
        () =>
            [...(board?.columns ?? []), ...(board?.lanes ?? []), ...(sections ?? [])].flatMap((g) =>
                g.user ? [g.user] : [],
            ),
        [board, sections],
    );
    const firstType =
        schema.types.find((t) => items.some((x) => x.type === t.name))?.name ?? schema.types[0]?.name ?? '';

    const first = view.new[0];
    const newLabel = view.new.length === 1 ? `New ${typeLabel(schema, first)}` : 'New Work Item';
    const start = (at?: Drop | null) =>
        setCreating({
            type: first ?? firstType,
            title: '',
            types: view.new.length ? view.new : undefined,
            fields: at?.fields,
            parent_id: at?.parent_id ?? undefined,
        });
    const canEdit = useCan('editor');
    const create: Create | null =
        first && canEdit ? { label: newLabel, initial: workflowFor(schema, first)?.initial ?? '' } : null;

    const keys = useMemo(
        () => ({
            c: () => canEdit && start(),
            ...Object.fromEntries(
                shell.views.slice(0, 9).map((v, i) => [String(i + 1), () => router.visit(`${base}/views/${v.name}`)]),
            ),
        }),
        [base, firstType, first, view.new, shell.views],
    );
    useKeys(keys);
    const defaultFilter = view.filters?.[0]?.name;
    const filterHref = (name: string) =>
        `${base}/views/${view.name}${name === defaultFilter ? '' : `?filter=${encodeURIComponent(name)}`}`;
    useEffect(
        () => rememberView(base, view.name, view.filter === defaultFilter ? undefined : view.filter),
        [base, view.name, view.filter, defaultFilter],
    );

    // A refusal names what was refused: the config's message gives only the reason.
    const fail = (what: string) => (e: Record<string, string>) =>
        toast.error(`Couldn't ${what}`, { description: Object.values(e).join(' ') });

    // The ways from the card's status into any of these. An unnamed transition
    // is what the server picks without `via`, so only the first one counts.
    const waysInto = (item: WorkItem, statuses: string[]): Way[] => {
        const wf = workflowFor(schema, item.type);
        if (!wf) return [];
        return statuses.flatMap((to) => {
            const all = transitionsTo(wf, item.status, to);
            return all.filter((t) => t.name || t === all.find((x) => !x.name)).map((t) => ({ t, to }));
        });
    };

    const edit = (item: WorkItem, d: Drop) => {
        const body: Record<string, Json> = { view: view.name };
        if (d.fields) body.fields = d.fields;
        if (d.parent_id !== undefined) body.parent_id = d.parent_id;
        if (Object.keys(body).length > 1) {
            router.patch(`${base}/items/${item.key}`, body, {
                preserveScroll: true,
                onError: fail(`update ${item.key}`),
            });
        }
    };

    const move = (item: WorkItem, d: Drop, { t, to }: Way) => {
        const names = moveForm(t, item);
        if (names.length > 0) {
            setPending({ item, to, options: [t], names });
            return;
        }
        router.post(
            `${base}/items/${item.key}/moves`,
            { to, via: t.name, fields: d.fields ?? {}, view: view.name },
            {
                preserveScroll: true,
                onError: fail(`move ${item.key} to ${statusLabel(schema, item.type, to)}`),
            },
        );
    };

    const run = (item: WorkItem, plan: Plan, way: Way | null) => {
        if (way) move(item, plan.edit, way);
        else edit(item, plan.edit);
    };

    const drop = (item: WorkItem, plan: Plan) => {
        const options = choices(plan);
        if (options.length === 1) run(item, plan, options[0]);
        else setChoosing({ item, plan });
    };

    return (
        <AppShell
            view={view.name}
            tabs={view.filters?.map((f) => ({
                label: f.label,
                href: filterHref(f.name),
                current: f.name === view.filter,
            }))}
            actions={
                canEdit ? (
                    <Button variant="primary" hint="C" onClick={() => keys.c()}>
                        {newLabel}
                    </Button>
                ) : (
                    <ReadOnly editors="editors" />
                )
            }
            keys={[
                ...(canEdit ? [['C', newLabel.toLowerCase()] as [string, string]] : []),
                [`1–${Math.min(shell.views.length, 9)}`, 'views'],
            ]}
        >
            <div className="flex flex-col">
                {board ? (
                    <BoardView
                        schema={schema}
                        items={items}
                        board={board}
                        show={view.show}
                        base={base}
                        waysInto={waysInto}
                        onDrop={drop}
                        create={create}
                        onCreate={(at) => start(at)}
                    />
                ) : sections ? (
                    <SectionsView
                        schema={schema}
                        items={items}
                        sections={sections}
                        show={view.show}
                        base={base}
                        storage={`sections:${base}:${view.name}`}
                        headings={view.sectionShow ?? []}
                        waysInto={waysInto}
                        onDrop={drop}
                        create={create}
                        onCreate={(at) => start(at)}
                    />
                ) : (
                    <ListView schema={schema} items={items} show={view.show} base={base} />
                )}
                {paging && <MoreRows paging={paging} only={['items', 'paging']} />}
            </div>

            <NewWorkItemDialog
                open={creating !== null}
                onClose={() => setCreating(null)}
                schema={schema}
                people={people}
                items={refs}
                action={`${base}/items`}
                draft={creating ?? undefined}
            />
            <DropDialog
                choosing={choosing}
                onClose={() => setChoosing(null)}
                schema={schema}
                onChoose={(way) => {
                    if (!choosing) return;
                    setChoosing(null);
                    run(choosing.item, choosing.plan, way);
                }}
            />
            <MoveDialog
                move={pending}
                onClose={() => setPending(null)}
                schema={schema}
                people={people}
                items={refs}
                action={(t) => `${base}/items/${t.key}/moves`}
                view={view.name}
            />
        </AppShell>
    );
}
