import { ChevronRight } from 'lucide-react';
import { router } from '@inertiajs/react';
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

interface Props extends Shell {
    view: { name: string; label: string; layout: 'board' | 'list' | 'backlog'; show: string[] | null };
    schema: Schema;
    members: UserRef[];
    tasks: Task[];
    board?: Board;
    skipped: string[] | null;
}

export default function Show({ view, schema, members, tasks, board, skipped, ...shell }: Props) {
    const base = `/w/${shell.workspace.slug}/${schema.key}`;
    const [creating, setCreating] = useState<NewTaskDraft | null>(null);
    const [pending, setPending] = useState<PendingMove | null>(null);
    const [choosing, setChoosing] = useState<{ task: Task; plan: Plan } | null>(null);
    const refs = useMemo(() => tasks.map((t) => ({ id: t.id, key: t.key, title: t.title, type: t.type })), [tasks]);
    const firstType =
        schema.types.find((t) => tasks.some((x) => x.type === t.name))?.name ?? schema.types[0]?.name ?? '';

    const keys = useMemo(
        () => ({
            c: () => setCreating({ type: firstType, title: '' }),
            ...Object.fromEntries(
                shell.views.slice(0, 9).map((v, i) => [String(i + 1), () => router.visit(`${base}/views/${v.name}`)]),
            ),
        }),
        [base, firstType, shell.views],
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
            router.patch(`${base}/tasks/${task.number}`, body, {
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
            `${base}/tasks/${task.number}/moves`,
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
            notice={
                skipped &&
                skipped.length > 0 && (
                    <div className="flex h-control flex-none items-center border-b border-line px-4 text-mute">
                        Not filtering by {skipped.join(', ')} yet: cycles aren't available.
                    </div>
                )
            }
            actions={
                <Button variant="primary" hint="C" onClick={() => keys.c()}>
                    New Task
                </Button>
            }
            keys={[
                ['C', 'new task'],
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
                action={(t) => `${base}/tasks/${t.number}/moves`}
                view={view.name}
            />
        </AppShell>
    );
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
}: {
    schema: Schema;
    tasks: Task[];
    board: Board;
    show: string[] | null;
    base: string;
    waysInto: (task: Task, statuses: string[]) => Way[];
    onDrop: (task: Task, plan: Plan) => void;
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
                                                onClick={() => router.visit(`${base}/tasks/${t.number}`)}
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
                        onClick={() => router.visit(`${base}/tasks/${t.number}`)}
                        onKeyDown={(e) => e.key === 'Enter' && router.visit(`${base}/tasks/${t.number}`)}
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
