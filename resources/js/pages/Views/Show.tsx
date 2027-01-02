import { router } from '@inertiajs/react';
import { ChevronLeft, ChevronRight, Plus } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { useCan } from '@/components/access';
import { Empty } from '@/components/Empty';
import { ReadOnly } from '@/components/ReadOnly';
import { AppShell } from '@/layouts/AppShell';

import { moveForm, statusLabel, transitionsTo, typeIcon, typeLabel, workflowFor } from '@/components/schema';
import { MoveDialog, NewWorkItemDialog, type NewWorkItemDraft, type PendingMove } from '@/components/WorkItemDialogs';

import { useKeys } from '@/components/keys';
import { rememberView, savePlace } from '@/components/lastView';
import { Button, IconButton } from '@/components/ui/button';

import { toast } from '@/components/ui/toast';
import type { CardLine, Json, Schema, Shell, WorkItem } from '@/types';
import {
    type Drop,
    type Way,
    type Plan,
    type Place,
    choices,
    attributesIn,
    type Board,
    type Create,
    type Section,
    type Paging,
} from '@/components/views/shared';
import { BoardView, DropDialog } from '@/components/views/Board';
import { addMonths, CalendarView, monthLabel, type Calendar } from '@/components/views/Calendar';
import { ListView } from '@/components/views/List';
import { MoreRows } from '@/components/views/MoreRows';
import { SectionsView } from '@/components/views/Sections';
import { type Bar, barKey, barParams, clearBar, FilterBar, narrowed, queryString } from '@/components/views/FilterBar';

interface Props extends Shell {
    view: {
        name: string;
        label: string;
        layout: 'board' | 'list' | 'backlog' | 'calendar';
        show: string[] | null;
        card?: CardLine[];
        previews?: boolean;
        starts?: string;
        ends?: string;
        sectionShow?: string[] | null;
        new: string[];
    };
    schema: Schema;
    items: WorkItem[];
    board?: Board;
    sections?: Section[];
    paging?: Paging;
    calendar?: Calendar;
    bar: Bar;
}

export default function Show({ view, schema, items, board, sections, paging, calendar, bar, ...shell }: Props) {
    const base = `/w/${shell.workspace.slug}/${schema.key}`;
    const [creating, setCreating] = useState<NewWorkItemDraft | null>(null);
    const [pending, setPending] = useState<PendingMove | null>(null);
    const [choosing, setChoosing] = useState<{ item: WorkItem; plan: Plan } | null>(null);
    const groups = useMemo(
        () => [...(board?.columns ?? []), ...(board?.lanes ?? []), ...(sections ?? [])],
        [board, sections],
    );
    // Work items the page shows, to show prefilled ids in the New dialog by.
    const refs = useMemo(
        () =>
            [
                ...items,
                ...(sections ?? []).flatMap((x) => (x.item ? [x.item] : [])),
                ...groups.flatMap((g) => (g.drop?.parent ? [g.drop.parent] : [])),
            ].map((t) => ({
                id: t.id,
                key: t.key,
                title: t.title,
                type: t.type,
            })),
        [items, sections, groups],
    );
    // The people its groups stand for, to show a prefilled person in the New dialog by.
    const people = useMemo(() => groups.flatMap((g) => (g.user ? [g.user] : [])), [groups]);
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
            tags: at?.tags,
        });
    const canEdit = useCan('editor');
    const create: Create | null =
        first && canEdit ? { label: newLabel, initial: workflowFor(schema, first)?.initial ?? '' } : null;
    // The field a calendar sets on a work item dropped or created on a day: its
    // start, or its end when it has no start field. One by a timestamp only
    // shows when things happened.
    const isDate = (name?: string) => !!name && schema.fields.some((f) => f.name === name && f.kind === 'date');
    const dateField = !calendar ? undefined : isDate(view.starts) ? view.starts : view.starts ? undefined : view.ends;

    // A view's address names a calendar's month, left out when it's the one
    // the view opens on, and keeps what the bar narrows by.
    const viewSearch = (month?: string) => {
        const q = new URLSearchParams();
        if (month && month !== calendar?.today.slice(0, 7)) q.set('month', month);
        return queryString(barParams(bar, q));
    };
    const toMonth = (month?: string) =>
        router.visit(`${base}/views/${view.name}${viewSearch(month ?? calendar?.today.slice(0, 7))}`);

    const keys = useMemo(
        () => ({
            c: () => canEdit && start(),
            ...(calendar ? { t: () => toMonth() } : {}),
            ...Object.fromEntries(
                shell.views.slice(0, 9).map((v, i) => [String(i + 1), () => router.visit(`${base}/views/${v.name}`)]),
            ),
        }),
        [base, firstType, first, view.new, shell.views, calendar],
    );
    useKeys(keys);
    // Coming back to the view also brings back its month, and the rows loaded so far.
    const here = new URLSearchParams(viewSearch(calendar?.month));
    if (paging && paging.rows > 100) here.set('rows', String(paging.rows));
    const remembered = queryString(here);
    useEffect(() => rememberView(base, view.name, remembered), [base, view.name, remembered]);
    useEffect(() => router.on('start', () => savePlace(base, view.name)), [base, view.name]);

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

    const place = (item: WorkItem, at: Place) =>
        router.put(
            `${base}/items/${item.key}/position`,
            { view: view.name, ...at },
            { preserveScroll: true, onError: fail(`move ${item.key}`) },
        );
    const ordered = canEdit && (view.layout === 'backlog' || view.layout === 'board');

    const edit = (item: WorkItem, d: Drop, at?: Place | null) => {
        const body: Record<string, Json> = { view: view.name, ...attributesIn(d) };
        if (d.fields) body.fields = d.fields;
        if (Object.keys(body).length > 1) {
            router.patch(
                `${base}/items/${item.key}`,
                { ...body, ...at },
                { preserveScroll: true, onError: fail(`update ${item.key}`) },
            );
        } else if (at) place(item, at);
    };

    const move = (item: WorkItem, d: Drop, { t, to }: Way, at?: Place | null) => {
        const names = moveForm(t, item);
        if (names.length > 0) {
            setPending({ item, to, options: [t], names, place: at, fields: d.fields, attributes: attributesIn(d) });
            return;
        }
        router.post(
            `${base}/items/${item.key}/moves`,
            { to, via: t.name, fields: d.fields ?? {}, ...attributesIn(d), view: view.name, ...at },
            {
                preserveScroll: true,
                onError: fail(`move ${item.key} to ${statusLabel(schema, item.type, to)}`),
            },
        );
    };

    const run = (item: WorkItem, plan: Plan, way: Way | null) => {
        if (way) move(item, plan.edit, way, plan.place);
        else edit(item, plan.edit, plan.place);
    };

    const reschedule = (item: WorkItem, day: string) =>
        router.put(
            `${base}/items/${item.key}/date`,
            { view: view.name, date: day },
            { preserveScroll: true, onError: fail(`move ${item.key}`) },
        );

    const drop = (item: WorkItem, plan: Plan) => {
        const options = choices(plan);
        if (options.length === 1) run(item, plan, options[0]);
        else setChoosing({ item, plan });
    };

    return (
        <AppShell
            view={view.name}
            commands={
                canEdit && view.new.length
                    ? [
                          {
                              label: 'Create',
                              items: view.new.map((type) => ({
                                  label: `New ${typeLabel(schema, type)}`,
                                  icon: typeIcon(schema, type) || Plus,
                                  onSelect: () =>
                                      setCreating({
                                          type,
                                          title: '',
                                          types: view.new,
                                      }),
                              })),
                          },
                      ]
                    : []
            }
            actions={
                <>
                    {calendar && (
                        <div className="flex items-center gap-1">
                            <span className="pr-2 font-semibold whitespace-nowrap">{monthLabel(calendar.month)}</span>
                            <IconButton label="Previous Month" onClick={() => toMonth(addMonths(calendar.month, -1))}>
                                <ChevronLeft size={14} aria-hidden="true" />
                            </IconButton>
                            <IconButton label="Next Month" onClick={() => toMonth(addMonths(calendar.month, 1))}>
                                <ChevronRight size={14} aria-hidden="true" />
                            </IconButton>
                            <Button hint="T" onClick={() => toMonth()} className="ml-1">
                                Today
                            </Button>
                        </div>
                    )}
                    {canEdit ? (
                        <Button variant="primary" hint="C" onClick={() => keys.c()}>
                            {newLabel}
                        </Button>
                    ) : (
                        <ReadOnly editors="editors" />
                    )}
                </>
            }
            notice={<FilterBar bar={bar} schema={schema} total={calendar ? undefined : paging?.total} />}
            keys={[
                barKey,
                ...(canEdit ? [['C', newLabel.toLowerCase()] as [string, string]] : []),
                ...(calendar ? [['T', 'today'] as [string, string]] : []),
                ...(ordered ? [['Space', 'move'] as [string, string]] : []),
                [`1–${Math.min(shell.views.length, 9)}`, 'views'],
            ]}
        >
            <div className="flex flex-col">
                {calendar ? (
                    <CalendarView
                        schema={schema}
                        items={items}
                        calendar={calendar}
                        starts={view.starts || undefined}
                        ends={view.ends || undefined}
                        show={view.show}
                        base={base}
                        paging={paging}
                        storage={`nodate:${base}:${view.name}`}
                        movable={canEdit && !!dateField}
                        onMove={reschedule}
                        create={dateField ? create : null}
                        onCreate={(day) => start({ fields: { [dateField!]: day } })}
                    />
                ) : items.length === 0 && narrowed(bar) ? (
                    <Empty action={<Button onClick={() => clearBar(bar)}>Clear Filters</Button>}>
                        Nothing matches.
                    </Empty>
                ) : board ? (
                    <BoardView
                        schema={schema}
                        items={items}
                        board={board}
                        show={view.show}
                        card={view.card ?? []}
                        previews={!!view.previews}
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
                        ordered={view.layout === 'backlog'}
                    />
                ) : items.length === 0 ? (
                    <Empty
                        action={
                            canEdit && (
                                <Button variant="primary" onClick={() => start()}>
                                    {newLabel}
                                </Button>
                            )
                        }
                    >
                        No work items here.
                    </Empty>
                ) : (
                    <ListView
                        schema={schema}
                        items={items}
                        show={view.show}
                        base={base}
                        onMove={ordered ? place : undefined}
                    />
                )}
                {paging && !calendar && <MoreRows paging={paging} only={['items', 'paging']} />}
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
                tags={[...new Set(items.flatMap((t) => t.tags))].sort()}
                action={(t) => `${base}/items/${t.key}/moves`}
                view={view.name}
            />
        </AppShell>
    );
}
