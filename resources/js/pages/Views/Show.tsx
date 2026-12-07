import { ChevronRight, Plus } from 'lucide-react';
import { Link, router } from '@inertiajs/react';
import { useEffect, useMemo, useState } from 'react';
import { AppShell } from '@/layouts/AppShell';
import { showValue } from '@/components/FieldInput';
import { moveForm, statusLabel, transitionsTo, typeLabel, workflowFor } from '@/components/schema';
import { MoveDialog, NewTaskDialog, type NewTaskDraft, type PendingMove } from '@/components/TaskDialogs';
import { focusRing } from '@/components/ui/styles';
import { TaskNav, TaskNavItem } from '@/components/ui/task-nav';
import { useKeys } from '@/components/keys';
import { rememberView } from '@/components/lastView';
import { Button } from '@/components/ui/button';
import { Modal } from '@/components/ui/dialog';
import { toast } from '@/components/ui/toast';
import type { Json, Schema, Shell, Task, Transition, UserRef } from '@/types';

// What a drop sets besides status.
interface Drop {
    fields?: Record<string, Json>;
    parent_id?: number;
}

interface Group {
    label: string;
    statuses?: string[] | null;
    drop: Drop | null;
}

// A way into a status: the transition and the status it's taken to.
interface Way {
    t: Transition;
    to: string;
}

// What dropping a card in a cell can do: set `edit`, and move through one of
// `ways`, or keep the card's status when `keep` is set.
interface Plan {
    edit: Drop;
    ways: Way[];
    keep: boolean;
}

// A drop's choices, in order: keeping the status (null), then each way.
const choices = (plan: Plan): (Way | null)[] => [...(plan.keep ? [null] : []), ...plan.ways];

interface Board {
    columns: Group[];
    lanes: Group[];
    swimlanes: boolean;
    cells: number[][][];
}

interface NewButton {
    type: string;
    label: string;
}

// Creating in a place (a section, a board cell): the view's first new button,
// for places that hold its type's first status.
interface Create {
    label: string;
    initial: string;
}

const holds = (statuses: string[] | null | undefined, status: string) => !statuses || statuses.includes(status);

// A list's section: its tasks in the view's order, and the task it stands
// for when the list is split by parent or a task field.
interface Section extends Group {
    task?: Task;
    tasks: number[];
}

interface Props extends Shell {
    view: {
        name: string;
        label: string;
        layout: 'board' | 'list' | 'backlog';
        show: string[] | null;
        sectionShow?: string[] | null;
        new: NewButton[];
    };
    schema: Schema;
    members: UserRef[];
    tasks: Task[];
    board?: Board;
    sections?: Section[];
}

export default function Show({ view, schema, members, tasks, board, sections, ...shell }: Props) {
    const base = `/w/${shell.workspace.slug}/${schema.key}`;
    const [creating, setCreating] = useState<NewTaskDraft | null>(null);
    const [pending, setPending] = useState<PendingMove | null>(null);
    const [choosing, setChoosing] = useState<{ task: Task; plan: Plan } | null>(null);
    const refs = useMemo(
        () => [...shell.targets, ...tasks.map((t) => ({ id: t.id, key: t.key, title: t.title, type: t.type }))],
        [shell.targets, tasks],
    );
    const firstType =
        schema.types.find((t) => tasks.some((x) => x.type === t.name))?.name ?? schema.types[0]?.name ?? '';

    const first = view.new[0];
    const start = (b: NewButton, at?: Drop | null) =>
        setCreating({
            type: b.type,
            title: '',
            label: b.label,
            fields: at?.fields,
            parent_id: at?.parent_id ?? undefined,
        });
    const create: Create | null = first
        ? { label: first.label, initial: workflowFor(schema, first.type)?.initial ?? '' }
        : null;

    const keys = useMemo(
        () => ({
            c: () => (first ? start(first) : setCreating({ type: firstType, title: '' })),
            ...Object.fromEntries(
                shell.views.slice(0, 9).map((v, i) => [String(i + 1), () => router.visit(`${base}/views/${v.name}`)]),
            ),
        }),
        [base, firstType, first, shell.views],
    );
    useKeys(keys);
    useEffect(() => rememberView(base, view.name), [base, view.name]);

    // A refusal names what was refused: the config's message gives only the reason.
    const fail = (what: string) => (e: Record<string, string>) =>
        toast.error(`Couldn't ${what}`, { description: Object.values(e).join(' ') });

    // The ways from the card's status into any of these. An unnamed transition
    // is what the server picks without `via`, so only the first one counts.
    const waysInto = (task: Task, statuses: string[]): Way[] => {
        const wf = workflowFor(schema, task.type);
        if (!wf) return [];
        return statuses.flatMap((to) => {
            const all = transitionsTo(wf, task.status, to);
            return all.filter((t) => t.name || t === all.find((x) => !x.name)).map((t) => ({ t, to }));
        });
    };

    const edit = (task: Task, d: Drop) => {
        const body: Record<string, Json> = { view: view.name };
        if (d.fields) body.fields = d.fields;
        if (d.parent_id !== undefined) body.parent_id = d.parent_id;
        if (Object.keys(body).length > 1) {
            router.patch(`${base}/tasks/${task.key}`, body, {
                preserveScroll: true,
                onError: fail(`update ${task.key}`),
            });
        }
    };

    const move = (task: Task, d: Drop, { t, to }: Way) => {
        const names = moveForm(t, task);
        if (names.length > 0) {
            setPending({ task, to, options: [t], names });
            return;
        }
        router.post(
            `${base}/tasks/${task.key}/moves`,
            { to, via: t.name, fields: d.fields ?? {}, view: view.name },
            {
                preserveScroll: true,
                onError: fail(`move ${task.key} to ${statusLabel(schema, task.type, to)}`),
            },
        );
    };

    const run = (task: Task, plan: Plan, way: Way | null) => {
        if (way) move(task, plan.edit, way);
        else edit(task, plan.edit);
    };

    const drop = (task: Task, plan: Plan) => {
        const options = choices(plan);
        if (options.length === 1) run(task, plan, options[0]);
        else setChoosing({ task, plan });
    };

    return (
        <AppShell
            shell={shell}
            view={view.name}
            actions={
                <>
                    {view.new.slice(1).map((b) => (
                        <Button key={b.type} onClick={() => start(b)}>
                            <Plus size={14} aria-hidden="true" />
                            {b.label}
                        </Button>
                    ))}
                    <Button variant="primary" hint="C" onClick={() => keys.c()}>
                        {first?.label ?? 'New Task'}
                    </Button>
                </>
            }
            keys={[
                ['C', (first?.label ?? 'New Task').toLowerCase()],
                [`1–${Math.min(shell.views.length, 9)}`, 'views'],
            ]}
        >
            <div className="flex flex-col">
                {board ? (
                    <BoardView
                        schema={schema}
                        tasks={tasks}
                        board={board}
                        show={view.show}
                        base={base}
                        waysInto={waysInto}
                        onDrop={drop}
                        create={create}
                        onCreate={(at) => first && start(first, at)}
                    />
                ) : sections ? (
                    <SectionsView
                        schema={schema}
                        tasks={tasks}
                        sections={sections}
                        show={view.show}
                        base={base}
                        storage={`sections:${base}:${view.name}`}
                        headings={view.sectionShow ?? []}
                        waysInto={waysInto}
                        onDrop={drop}
                        create={create}
                        onCreate={(at) => first && start(first, at)}
                    />
                ) : (
                    <ListView schema={schema} tasks={tasks} show={view.show} base={base} />
                )}
            </div>

            <NewTaskDialog
                open={creating !== null}
                onClose={() => setCreating(null)}
                schema={schema}
                members={members}
                tasks={refs}
                action={`${base}/tasks`}
                draft={creating ?? undefined}
            />
            <DropDialog
                choosing={choosing}
                onClose={() => setChoosing(null)}
                schema={schema}
                onChoose={(way) => {
                    if (!choosing) return;
                    setChoosing(null);
                    run(choosing.task, choosing.plan, way);
                }}
            />
            <MoveDialog
                move={pending}
                onClose={() => setPending(null)}
                schema={schema}
                members={members}
                tasks={refs}
                action={(t) => `${base}/tasks/${t.key}/moves`}
                view={view.name}
            />
        </AppShell>
    );
}

// A section heading's detail: dates read with their field's label ("Ends
// Dec 10, 2026"), since a bare date doesn't say which one it is.
function detail(schema: Schema, task: Task, name: string): string {
    const v = attribute(schema, task, name);
    const field = schema.fields.find((f) => f.name === name);
    return v && field?.kind === 'date' ? `${field.label} ${v}` : v;
}

function attribute(schema: Schema, task: Task, name: string): string {
    switch (name) {
        case 'key':
            return task.key;
        case 'title':
            return task.title;
        case 'type':
            return typeLabel(schema, task.type);
        case 'status':
            return statusLabel(schema, task.type, task.status);
        case 'tags':
            return task.tags.map((t) => `#${t}`).join(' ');
        case 'parent':
            return task.parent?.key ?? '';
        case 'description':
            return task.description ?? '';
        case 'created_at':
        case 'updated_at':
        case 'status_changed_at': {
            const at = {
                created_at: task.createdAt,
                updated_at: task.updatedAt,
                status_changed_at: task.statusChangedAt,
            }[name];
            return new Date(at).toLocaleDateString();
        }
    }
    const f = schema.fields.find((x) => x.name === name);
    return showValue(f, task.fields[name]);
}

function labelOf(schema: Schema, name: string): string {
    const f = schema.fields.find((x) => x.name === name);
    if (f) return f.label;
    return name.replace(/_/g, ' ').replace(/^./, (c) => c.toUpperCase());
}

function BoardView({
    schema,
    tasks,
    board,
    show,
    base,
    waysInto,
    onDrop,
    create,
    onCreate,
}: {
    schema: Schema;
    tasks: Task[];
    board: Board;
    show: string[] | null;
    base: string;
    waysInto: (task: Task, statuses: string[]) => Way[];
    onDrop: (task: Task, plan: Plan) => void;
    create: Create | null;
    onCreate: (at: Drop | null) => void;
}) {
    const byId = new Map(tasks.map((t) => [t.id, t]));
    const [dragging, setDragging] = useState<{ task: Task; lane: number; column: number } | null>(null);
    const [over, setOver] = useState<string | null>(null);
    const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
    const toggle = (label: string) =>
        setCollapsed((prev) => {
            const next = new Set(prev);
            if (next.has(label)) next.delete(label);
            else next.add(label);
            return next;
        });
    const counts = board.columns.map((_, j) => board.cells.reduce((n, lane) => n + lane[j].length, 0));
    // The last column closes with a line just outside it, which the board clips
    // when the columns reach its edge, so it shows only beside spare space.
    const edge = 'last:border-r-0 last:shadow-edge';
    const grid = {
        gridTemplateColumns: `repeat(${board.columns.length}, minmax(14rem, 24rem))`,
    };

    // What dropping the dragged card in a cell can do, or null if it can't go there.
    const target = (lane: number, column: number): Plan | null => {
        if (!dragging) return null;
        const { task } = dragging;
        const col = board.columns[column];
        const row = board.lanes[lane];
        const edit: Drop = {};
        if (column !== dragging.column && col.drop) Object.assign(edit, col.drop);
        if (lane !== dragging.lane && row.drop) {
            edit.fields = { ...edit.fields, ...row.drop.fields };
            if (row.drop.parent_id !== undefined) edit.parent_id = row.drop.parent_id;
        }
        // The statuses the card may end in: the column's, narrowed by the lane's
        // when the card changes lane.
        let statuses = col.statuses;
        if (lane !== dragging.lane && row.statuses) {
            statuses = statuses ? statuses.filter((st) => row.statuses!.includes(st)) : row.statuses;
        }
        const keep = !statuses || statuses.includes(task.status);
        const ways = statuses
            ? waysInto(
                  task,
                  statuses.filter((st) => st !== task.status),
              )
            : [];
        if (!keep && ways.length === 0) return null;
        return { edit, ways, keep };
    };

    return (
        <TaskNav aria-label="Tasks" className="min-w-min overflow-x-clip">
            {/* The line under the headers runs the full width, like the swimlane bars; the
                cover above hides whatever an overscroll bounce moves over the stuck header. */}
            <div
                className="sticky top-0 z-10 grid bg-bg before:absolute before:inset-x-0 before:bottom-full before:h-screen before:bg-bg after:absolute after:inset-x-0 after:bottom-0 after:h-px after:bg-line"
                style={grid}
            >
                {board.columns.map((c, j) => (
                    <header
                        key={c.label}
                        className={`flex h-control items-center gap-2 border-r border-b border-line px-4 ${edge}`}
                    >
                        <span className="font-semibold">{c.label}</span>
                        <span className="text-mute">{counts[j]}</span>
                    </header>
                ))}
            </div>
            {board.lanes.map((lane, i) => (
                <div key={i} className="border-b border-line">
                    {board.swimlanes && (
                        <button
                            type="button"
                            aria-expanded={!collapsed.has(lane.label)}
                            onClick={() => toggle(lane.label)}
                            className={`sticky left-0 flex h-control w-full cursor-pointer items-center gap-2 border-b border-line bg-soft px-4 text-left ${focusRing}`}
                        >
                            <span className="font-semibold">{lane.label}</span>
                            <span className="text-mute">{board.cells[i].reduce((n, c) => n + c.length, 0)}</span>
                            <ChevronRight
                                size={14}
                                aria-hidden="true"
                                className={`text-mute transition-transform ${collapsed.has(lane.label) ? '' : 'rotate-90'}`}
                            />
                        </button>
                    )}
                    <div className="-mb-px grid" style={grid} hidden={collapsed.has(lane.label)}>
                        {board.columns.map((_, j) => {
                            const id = `${i}:${j}`;
                            const d = target(i, j);
                            return (
                                <section
                                    key={j}
                                    onDragOver={(e) => {
                                        if (!d) return;
                                        e.preventDefault();
                                        setOver(id);
                                    }}
                                    onDragLeave={(e) => {
                                        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOver(null);
                                    }}
                                    onDrop={(e) => {
                                        e.preventDefault();
                                        setOver(null);
                                        if (dragging && d) onDrop(dragging.task, d);
                                    }}
                                    className={`relative min-h-16 border-r border-line transition-opacity ${edge} ${over === id ? 'bg-accent-soft' : ''} ${dragging && !d ? 'opacity-40' : ''}`}
                                >
                                    {board.cells[i][j].map((taskId) => {
                                        const t = byId.get(taskId);
                                        if (!t) return null;
                                        return (
                                            <TaskNavItem
                                                key={t.id}
                                                value={String(t.id)}
                                                draggable
                                                onClick={() => router.visit(`${base}/tasks/${t.key}`)}
                                                onDragStart={() => setDragging({ task: t, lane: i, column: j })}
                                                onDragEnd={() => setDragging(null)}
                                                className={`flex w-full cursor-pointer flex-col gap-1 border-b border-line px-4 py-2.5 text-left hover:bg-soft ${focusRing}`}
                                            >
                                                <span className="flex items-center gap-2 text-meta text-mute">
                                                    <span>{t.key}</span>
                                                    <span>{typeLabel(schema, t.type)}</span>
                                                </span>
                                                <span className="leading-snug">{t.title}</span>
                                                {show && show.length > 0 && (
                                                    <span className="flex flex-wrap gap-x-3 text-meta text-mute">
                                                        {show.map((name) => {
                                                            const v = attribute(schema, t, name);
                                                            return v ? <span key={name}>{v}</span> : null;
                                                        })}
                                                    </span>
                                                )}
                                            </TaskNavItem>
                                        );
                                    })}
                                    {create &&
                                        holds(board.columns[j].statuses, create.initial) &&
                                        holds(lane.statuses, create.initial) && (
                                            <AddRow
                                                label={create.label}
                                                onClick={() =>
                                                    onCreate({
                                                        fields: {
                                                            ...board.columns[j].drop?.fields,
                                                            ...lane.drop?.fields,
                                                        },
                                                        parent_id:
                                                            lane.drop?.parent_id ?? board.columns[j].drop?.parent_id,
                                                    })
                                                }
                                            />
                                        )}
                                </section>
                            );
                        })}
                    </div>
                </div>
            ))}
        </TaskNav>
    );
}

function ListView({
    schema,
    tasks,
    show,
    base,
}: {
    schema: Schema;
    tasks: Task[];
    show: string[] | null;
    base: string;
}) {
    const columns = (show ?? []).filter((n) => n !== 'title' && n !== 'key');
    return (
        <table className="w-full border-collapse">
            <thead>
                <tr className="h-control border-b border-line text-left text-mute">
                    <th className="w-px pr-6 pl-4 font-normal whitespace-nowrap">Key</th>
                    <th className="pr-4 font-normal">Title</th>
                    {columns.map((n) => (
                        <th key={n} className="pr-4 font-normal">
                            {labelOf(schema, n)}
                        </th>
                    ))}
                </tr>
            </thead>
            <TaskNav aria-label="Tasks" render={<tbody />}>
                {tasks.length === 0 && (
                    <tr>
                        <td colSpan={columns.length + 2} className="px-4 py-8 text-mute">
                            No tasks match this view.
                        </td>
                    </tr>
                )}
                {tasks.map((t) => (
                    <TaskNavItem
                        key={t.id}
                        value={String(t.id)}
                        render={<tr />}
                        onClick={() => router.visit(`${base}/tasks/${t.key}`)}
                        onKeyDown={(e) => e.key === 'Enter' && router.visit(`${base}/tasks/${t.key}`)}
                        className={`h-control cursor-pointer border-b border-line hover:bg-soft ${focusRing}`}
                    >
                        <td className="pr-6 pl-4 whitespace-nowrap text-mute">{t.key}</td>
                        <td className="pr-4">{t.title}</td>
                        {columns.map((n) => (
                            <td key={n} className="pr-4 text-mute">
                                {attribute(schema, t, n)}
                            </td>
                        ))}
                    </TaskNavItem>
                ))}
            </TaskNav>
        </table>
    );
}

// Which sections the viewer has collapsed, kept in this browser.
function useCollapsed(key: string) {
    const [collapsed, setCollapsed] = useState<Set<string>>(() => {
        try {
            return new Set(JSON.parse(localStorage.getItem(key) ?? '[]') as string[]);
        } catch {
            return new Set();
        }
    });
    const toggle = (label: string) =>
        setCollapsed((prev) => {
            const next = new Set(prev);
            if (next.has(label)) next.delete(label);
            else next.add(label);
            try {
                localStorage.setItem(key, JSON.stringify([...next]));
            } catch {
                // Private windows may refuse storage; collapsing still works until reload.
            }
            return next;
        });
    return [collapsed, toggle] as const;
}

function SectionsView({
    schema,
    tasks,
    sections,
    show,
    base,
    storage,
    headings,
    waysInto,
    onDrop,
    create,
    onCreate,
}: {
    schema: Schema;
    tasks: Task[];
    sections: Section[];
    show: string[] | null;
    base: string;
    storage: string;
    headings: string[];
    waysInto: (task: Task, statuses: string[]) => Way[];
    onDrop: (task: Task, plan: Plan) => void;
    create: Create | null;
    onCreate: (at: Drop | null) => void;
}) {
    const byId = new Map(tasks.map((t) => [t.id, t]));
    const [collapsed, toggle] = useCollapsed(storage);
    const [dragging, setDragging] = useState<{ task: Task; from: number } | null>(null);
    const [over, setOver] = useState<number | null>(null);
    const columns = (show ?? []).filter((n) => n !== 'title' && n !== 'key');
    const span = columns.length + 2;
    const total = schema.fields.find((f) => f.kind === 'number' && show?.includes(f.name));
    const target = (to: number): Plan | null => {
        if (!dragging || to === dragging.from) return null;
        const { task } = dragging;
        const s = sections[to];
        if (!s.drop && !s.statuses) return null;
        const keep = !s.statuses || s.statuses.includes(task.status);
        const ways = s.statuses
            ? waysInto(
                  task,
                  s.statuses.filter((st) => st !== task.status),
              )
            : [];
        if (!keep && ways.length === 0) return null;
        return { edit: s.drop ?? {}, ways, keep };
    };

    return (
        <TaskNav aria-label="Tasks" render={<table className="w-full border-collapse" />}>
            <thead>
                <tr className="h-control border-b border-line text-left text-mute">
                    <th className="w-px pr-6 pl-4 font-normal whitespace-nowrap">Key</th>
                    <th className="pr-4 font-normal">Title</th>
                    {columns.map((n) => (
                        <th key={n} className="pr-4 font-normal">
                            {labelOf(schema, n)}
                        </th>
                    ))}
                </tr>
            </thead>
            {sections.map((s, i) => {
                const sum = total
                    ? s.tasks.reduce((n, id) => {
                          const v = byId.get(id)?.fields[total.name];
                          return n + (typeof v === 'number' ? v : 0);
                      }, 0)
                    : null;
                const plan = target(i);
                const open = !collapsed.has(s.label);
                return (
                    <tbody
                        key={s.label}
                        onDragOver={(e) => {
                            if (!plan) return;
                            e.preventDefault();
                            setOver(i);
                        }}
                        onDragLeave={(e) => {
                            if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOver(null);
                        }}
                        onDrop={(e) => {
                            e.preventDefault();
                            setOver(null);
                            if (dragging && plan) onDrop(dragging.task, plan);
                        }}
                        className={`transition-opacity ${over === i ? 'bg-accent-soft' : ''} ${dragging && !plan && dragging.from !== i ? 'opacity-40' : ''}`}
                    >
                        <tr className="border-b border-line bg-soft">
                            <td colSpan={span} className="p-0">
                                <div className="flex min-h-control items-center gap-x-3 pl-4">
                                    {s.task && headings.includes('key') && (
                                        <span className="text-mute">{s.task.key}</span>
                                    )}
                                    {s.task ? (
                                        <Link
                                            href={`${base}/tasks/${s.task.key}`}
                                            className={`font-semibold hover:text-accent-text hover:underline ${focusRing}`}
                                        >
                                            {s.label}
                                        </Link>
                                    ) : (
                                        <span className="font-semibold">{s.label}</span>
                                    )}
                                    <button
                                        type="button"
                                        aria-expanded={open}
                                        aria-label={`${open ? 'Collapse' : 'Expand'} ${s.label}`}
                                        onClick={() => toggle(s.label)}
                                        className={`flex min-h-control min-w-0 flex-1 cursor-pointer items-center gap-3 py-1 pr-4 text-left ${focusRing}`}
                                    >
                                        <span className="min-w-0 truncate text-mute">
                                            {[
                                                ...(s.task
                                                    ? headings
                                                          .filter((name) => name !== 'key')
                                                          .map((name) => detail(schema, s.task!, name))
                                                    : []),
                                                `${s.tasks.length} ${s.tasks.length === 1 ? 'task' : 'tasks'}`,
                                                ...(sum !== null ? [`${sum} ${total!.label.toLowerCase()}`] : []),
                                            ]
                                                .filter(Boolean)
                                                .join(' · ')}
                                        </span>
                                        <ChevronRight
                                            size={14}
                                            aria-hidden="true"
                                            className={`flex-none text-mute transition-transform ${open ? 'rotate-90' : ''}`}
                                        />
                                    </button>
                                </div>
                            </td>
                        </tr>
                        {open && s.tasks.length === 0 && (
                            <tr className="border-b border-line">
                                <td colSpan={span} className="px-4 py-3 text-mute">
                                    {s.drop || s.statuses ? 'Drag tasks here.' : 'No tasks.'}
                                </td>
                            </tr>
                        )}
                        {open &&
                            s.tasks.map((id) => {
                                const t = byId.get(id);
                                if (!t) return null;
                                return (
                                    <TaskNavItem
                                        key={t.id}
                                        value={String(t.id)}
                                        render={<tr />}
                                        draggable
                                        onDragStart={() => setDragging({ task: t, from: i })}
                                        onDragEnd={() => setDragging(null)}
                                        onClick={() => router.visit(`${base}/tasks/${t.key}`)}
                                        onKeyDown={(e) => e.key === 'Enter' && router.visit(`${base}/tasks/${t.key}`)}
                                        className={`h-control cursor-pointer border-b border-line hover:bg-soft ${focusRing}`}
                                    >
                                        <td className="pr-6 pl-4 whitespace-nowrap text-mute">{t.key}</td>
                                        <td className="pr-4">{t.title}</td>
                                        {columns.map((n) => (
                                            <td key={n} className="pr-4 text-mute">
                                                {attribute(schema, t, n)}
                                            </td>
                                        ))}
                                    </TaskNavItem>
                                );
                            })}
                        {open && create && (s.drop || s.statuses) && holds(s.statuses, create.initial) && (
                            <tr className="border-b border-line">
                                <td colSpan={span} className="p-0">
                                    <AddRow label={create.label} onClick={() => onCreate(s.drop)} />
                                </td>
                            </tr>
                        )}
                    </tbody>
                );
            })}
        </TaskNav>
    );
}

function AddRow({ label, onClick }: { label: string; onClick: () => void }) {
    return (
        <button
            type="button"
            onClick={onClick}
            className={`flex h-control w-full cursor-pointer items-center gap-2 px-4 text-left text-mute hover:bg-soft ${focusRing}`}
        >
            <Plus size={14} aria-hidden="true" />
            {label}
        </button>
    );
}

// Asks which way a dropped card goes when the cell allows more than one.
function DropDialog({
    choosing,
    onClose,
    schema,
    onChoose,
}: {
    choosing: { task: Task; plan: Plan } | null;
    onClose: () => void;
    schema: Schema;
    onChoose: (way: Way | null) => void;
}) {
    const options = choosing ? choices(choosing.plan) : [];
    const label = (task: Task, w: Way | null) =>
        w
            ? w.t.label || `Move to ${statusLabel(schema, task.type, w.to)}`
            : `Keep in ${statusLabel(schema, task.type, task.status)}`;
    const keydown = (e: React.KeyboardEvent<HTMLDivElement>) => {
        const n = Number(e.key);
        if (n >= 1 && n <= options.length) {
            e.preventDefault();
            onChoose(options[n - 1]);
            return;
        }
        if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
        e.preventDefault();
        const all = [...e.currentTarget.querySelectorAll<HTMLElement>('button')];
        const at = all.indexOf(document.activeElement as HTMLElement);
        all[(at + (e.key === 'ArrowDown' ? 1 : all.length - 1)) % all.length]?.focus();
    };
    return (
        <Modal
            open={choosing !== null}
            onOpenChange={(o) => !o && onClose()}
            title={choosing ? `Move ${choosing.task.key}` : ''}
        >
            {choosing && (
                <div className="flex flex-col gap-2" onKeyDown={keydown}>
                    {options.map((w, k) => (
                        <Button
                            key={w ? `${w.t.name}:${w.to}` : 'keep'}
                            hint={String(k + 1)}
                            data-autofocus={k === 0 ? true : undefined}
                            onClick={() => onChoose(w)}
                            className="w-full justify-between"
                        >
                            {label(choosing.task, w)}
                        </Button>
                    ))}
                </div>
            )}
        </Modal>
    );
}
