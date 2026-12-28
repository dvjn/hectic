import { ArrowRight, ArrowUpRight, Copy, Link2, Play, Trash } from 'lucide-react';

import { Link, router } from '@inertiajs/react';
import { Fragment, useMemo, useState } from 'react';
import { useCan } from '@/components/access';
import { ReadOnly } from '@/components/ReadOnly';
import { AppShell } from '@/layouts/AppShell';
import { refsIn, showValue } from '@/components/FieldInput';
import {
    actionsFrom,
    fieldsFor,
    moveForm,
    statusLabel,
    transitionsTo,
    typeLabel,
    workflowFor,
} from '@/components/schema';
import { useKeys } from '@/components/keys';
import { lastView } from '@/components/lastView';
import { MoveDialog, ParentInput, type PendingMove } from '@/components/WorkItemDialogs';
import { Button } from '@/components/ui/button';
import { MultiPicker } from '@/components/ui/combobox';
import { ConfirmDialog } from '@/components/ui/dialog';
import { Field as Row } from '@/components/ui/field';
import { focusRing, heading } from '@/components/ui/styles';
import { LongText } from '@/components/LongText';
import { toast } from '@/components/ui/toast';
import { Tip } from '@/components/ui/tooltip';
import type { Command, Json, Schema, Shell, WorkItem } from '@/types';
import { FieldEditor } from '@/components/FieldEditor';
import { History, type HistoryPage } from '@/components/WorkItemHistory';
import { CommandDialog } from '@/components/WorkItemDialogs';

interface Props extends Shell {
    schema: Schema;
    item: WorkItem;
    computed: Record<string, { value: unknown; error?: string }>;
    // Changes, newest first, and the work items their diffs name.
    history: HistoryPage;
    tags: string[];
}

export default function Show({ schema, item, computed, history, tags, ...shell }: Props) {
    const base = `/w/${shell.workspace.slug}/${schema.key}`;
    const url = `${base}/items/${item.key}`;
    const [errors, setErrors] = useState<Record<string, string>>({});
    const [running, setRunning] = useState<Command | null>(null);
    const commands = schema.commands.filter((c) => !c.types || c.types.includes(item.type));
    // A command without input runs at once; one with input asks for it first.
    const run = (name: string) =>
        router.post(
            `${url}/commands`,
            { name, input: null },
            {
                preserveScroll: true,
                onSuccess: () => toast.success(`Ran ${name}`),
                onError: (e) => toast.error(`Couldn't run ${name}`, { description: Object.values(e).join(' ') }),
            },
        );
    const [pending, setPending] = useState<PendingMove | null>(null);
    const wf = workflowFor(schema, item.type);

    const save = (data: Record<string, Json>, done?: () => void, failed?: (e: Record<string, string>) => void) =>
        router.patch(url, data, {
            preserveScroll: true,
            onError: (e) => {
                // A refusal of the whole change has no field to show it on.
                const { change, ...fields } = e;
                if (change) toast.error("Couldn't save", { description: change });
                setErrors(fields);
                failed?.(e);
            },
            onSuccess: () => {
                setErrors({});
                done?.();
            },
        });

    const move = (to: string, via?: string) => {
        if (!wf) return;
        const options = transitionsTo(wf, item.status, to).filter((t) => !via || t.name === via);
        if (options.length === 0) return;
        const names = moveForm(options[0], item);
        if (names.length > 0) {
            setPending({ item, to, options, names });
            return;
        }
        router.post(
            `${url}/moves`,
            { to, via: options[0].name },
            {
                preserveScroll: true,
                onError: (e) =>
                    toast.error(`Couldn't move to ${statusLabel(schema, item.type, to)}`, {
                        description: Object.values(e).join(' '),
                    }),
            },
        );
    };

    const remembered = lastView(base);
    const from = shell.views.find((v) => v.name === remembered?.view) ?? shell.views[0];
    const back = from ? `${base}/views/${from.name}${from.name === remembered?.view ? remembered.search : ''}` : base;
    const keys = useMemo(() => ({ Escape: () => router.visit(back) }), [back]);
    useKeys(keys);
    const [deleting, setDeleting] = useState(false);
    const canEdit = useCan('editor');
    const copy = (text: string, what: string) =>
        navigator.clipboard.writeText(text).then(
            () => toast.success(`${what} copied`),
            () => toast.error(`Couldn't copy the ${what.toLowerCase()}`),
        );

    const parentUrl = item.parent ? `${base}/items/${item.parent.key}` : '';
    const hasParent = schema.types.some((t) => t.children.includes(item.type));
    const known = refsIn(item);
    const fields = fieldsFor(schema, item.type, item.status);

    return (
        <AppShell
            trail={
                item.parent
                    ? [
                          {
                              label: item.parent.key,
                              href: parentUrl,
                              menu: [
                                  { label: 'Open', icon: ArrowUpRight, onSelect: () => router.visit(parentUrl) },
                                  {
                                      label: 'Copy Link',
                                      icon: Link2,
                                      separated: true,
                                      onSelect: () => copy(window.location.origin + parentUrl, 'Link'),
                                  },
                                  { label: 'Copy Key', icon: Copy, onSelect: () => copy(item.parent!.key, 'Key') },
                              ],
                          },
                      ]
                    : []
            }
            title={item.key}
            commands={[
                {
                    label: item.key,
                    items: [
                        ...(canEdit && wf
                            ? [
                                  ...actionsFrom(wf, item.status).map(({ transition, to }) => ({
                                      label: transition.label,
                                      icon: ArrowRight,
                                      onSelect: () => move(to, transition.name),
                                  })),
                                  ...wf.statuses
                                      .filter((st) => transitionsTo(wf, item.status, st.name).some((t) => !t.name))
                                      .map((st) => ({
                                          label: `Move to ${st.label}`,
                                          icon: ArrowRight,
                                          onSelect: () => move(st.name),
                                      })),
                                  ...commands.map((c) => ({
                                      label: c.input ? `${c.name}…` : c.name,
                                      icon: Play,
                                      onSelect: () => (c.input ? setRunning(c) : run(c.name)),
                                  })),
                              ]
                            : []),
                        { label: 'Copy Link', icon: Link2, onSelect: () => copy(window.location.origin + url, 'Link') },
                        { label: 'Copy Key', icon: Copy, onSelect: () => copy(item.key, 'Key') },
                    ],
                },
            ]}
            titleMenu={[
                { label: 'Copy Link', icon: Link2, onSelect: () => copy(window.location.origin + url, 'Link') },
                { label: 'Copy Key', icon: Copy, onSelect: () => copy(item.key, 'Key') },
                ...(canEdit
                    ? [
                          ...commands.map((c, i) => ({
                              label: c.input ? `${c.name}…` : c.name,
                              icon: Play,
                              separated: i === 0,
                              onSelect: () => (c.input ? setRunning(c) : run(c.name)),
                          })),
                          {
                              label: 'Delete',
                              icon: Trash,
                              danger: true,
                              separated: true,
                              onSelect: () => setDeleting(true),
                          },
                      ]
                    : []),
            ]}
            actions={
                <>
                    {!canEdit && <ReadOnly editors="editors" />}
                    <ConfirmDialog
                        open={deleting}
                        onOpenChange={setDeleting}
                        title={`Delete ${item.key}?`}
                        description="Deleting a work item can't be undone. Its history keeps a copy."
                        confirmLabel="Delete"
                        typeToConfirm={item.key}
                        onConfirm={() =>
                            router.delete(from ? `${url}?view=${encodeURIComponent(from.name)}` : url, {
                                onError: (e) =>
                                    toast.error(`Couldn't delete ${item.key}`, {
                                        description: Object.values(e).join(' '),
                                    }),
                            })
                        }
                    />
                </>
            }
            keys={[['Esc', `back to ${from?.label ?? 'the board'}`]]}
        >
            <CommandDialog command={running} onClose={() => setRunning(null)} action={`${url}/commands`} />
            <fieldset disabled={!canEdit} className="flex min-h-full min-w-0 flex-col md:flex-row">
                <section className="flex min-w-0 flex-1 flex-col gap-5 border-line p-4 max-md:border-b md:border-r">
                    <div className="flex flex-col gap-1">
                        <div className="flex items-center gap-2 text-mute">
                            <span>{typeLabel(schema, item.type)}</span>
                            <span aria-hidden="true">·</span>
                            <span className="font-semibold text-fg">{statusLabel(schema, item.type, item.status)}</span>
                        </div>
                        <input
                            key={`title-${item.title}`}
                            className={`w-full bg-transparent px-1 py-1 -mx-1 text-xl leading-tight font-semibold ${focusRing}`}
                            defaultValue={item.title}
                            onBlur={(e) => {
                                const input = e.target;
                                if (input.value === item.title) return;
                                save({ title: input.value }, undefined, (err) => {
                                    if (err.change) input.value = item.title;
                                });
                            }}
                            onKeyDown={(e) => {
                                if (e.key === 'Escape') e.currentTarget.value = item.title;
                                if (e.key === 'Enter' || e.key === 'Escape') e.currentTarget.blur();
                            }}
                        />
                        {errors.title && <p className="text-danger">{errors.title}</p>}
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                        {wf &&
                            actionsFrom(wf, item.status).map(({ transition, to }) => (
                                <Button key={`${transition.name}-${to}`} onClick={() => move(to, transition.name)}>
                                    {transition.label}
                                </Button>
                            ))}
                        {wf &&
                            wf.statuses
                                .filter((st) => transitionsTo(wf, item.status, st.name).some((t) => !t.name))
                                .map((st) => (
                                    <Button key={st.name} onClick={() => move(st.name)}>
                                        Move to {st.label}
                                    </Button>
                                ))}
                        {commands.length > 0 && <span aria-hidden="true" className="mx-1 h-4 w-px bg-line" />}
                        {commands.map((c) => {
                            const button = (
                                <Button onClick={() => (c.input ? setRunning(c) : run(c.name))}>
                                    <Play size={14} aria-hidden="true" className="text-mute" />
                                    {c.input ? `${c.name}…` : c.name}
                                </Button>
                            );
                            return c.description ? (
                                <Tip key={c.name} content={c.description}>
                                    {button}
                                </Tip>
                            ) : (
                                <Fragment key={c.name}>{button}</Fragment>
                            );
                        })}
                    </div>

                    <Row label="Description" error={errors.description}>
                        <LongText
                            label="Description"
                            value={item.description ?? ''}
                            draftKey={`${url}/description`}
                            placeholder="Add a description"
                            onSave={(v, done, failed) => save({ description: v }, done, failed)}
                        />
                    </Row>
                    <Row label="Tags" error={errors.tags}>
                        <MultiPicker
                            label="Tags"
                            create
                            placeholder="Add a tag…"
                            options={[...new Set([...tags, ...item.tags])].map((t) => ({ value: t, label: t }))}
                            value={item.tags}
                            onChange={(next) => save({ tags: next })}
                        />
                    </Row>

                    <h2 className={`mt-2 border-b border-line pb-1 ${heading}`}>Activity</h2>
                    <History schema={schema} item={item} history={history} />
                </section>

                <aside className="flex flex-none flex-col gap-4 p-4 md:w-80">
                    {hasParent && (
                        <Row label="Parent" error={errors.parent}>
                            <ParentInput
                                type={item.type}
                                known={item.parent ? [item.parent] : []}
                                value={item.parent ? String(item.parent.id) : null}
                                onChange={(v) => save(v ? { parent_id: Number(v) } : { remove_parent: true })}
                            />
                            {item.parent && (
                                <Link
                                    href={parentUrl}
                                    className={`-mx-1 flex items-center gap-1 self-start px-1 text-meta text-mute hover:bg-soft hover:text-fg ${focusRing}`}
                                >
                                    Open {item.parent.key}
                                    <ArrowUpRight size={12} aria-hidden="true" />
                                </Link>
                            )}
                        </Row>
                    )}
                    {fields.map((f) =>
                        f.kind === 'computed' ? (
                            <Row key={f.name} label={f.label}>
                                <span className={computed[f.name]?.error ? 'text-danger' : ''}>
                                    {computed[f.name]?.error ?? (showValue(f, computed[f.name]?.value) || '—')}
                                </span>
                            </Row>
                        ) : (
                            <Row
                                key={f.name}
                                label={f.label + (f.required ? ' *' : '')}
                                error={errors[`fields.${f.name}`]}
                            >
                                {f.kind === 'text' && f.multiline ? (
                                    <LongText
                                        label={f.label}
                                        value={(item.fields[f.name] as string | null) ?? ''}
                                        draftKey={`${url}/fields.${f.name}`}
                                        placeholder={`Add ${f.label.toLowerCase()}`}
                                        onSave={(v, done, failed) =>
                                            save({ fields: { [f.name]: v || null } }, done, failed)
                                        }
                                    />
                                ) : (
                                    <FieldEditor field={f} item={item} save={save} />
                                )}
                            </Row>
                        ),
                    )}
                </aside>
            </fieldset>

            <MoveDialog
                move={pending}
                onClose={() => setPending(null)}
                schema={schema}
                items={known}
                action={() => `${url}/moves`}
            />
        </AppShell>
    );
}
