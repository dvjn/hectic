import { ArrowRight, ArrowUpRight, Copy, Link2, Play, Trash } from 'lucide-react';

import { router } from '@inertiajs/react';
import { Fragment, useMemo, useRef, useState } from 'react';
import { useCan } from '@/components/access';
import { ReadOnly } from '@/components/ReadOnly';
import { AppShell } from '@/layouts/AppShell';
import { Icon } from '@/components/Icon';
import { refsIn, refsOf, showValue } from '@/components/FieldInput';
import {
    actionsFrom,
    fieldIcon,
    fieldsFor,
    moveForm,
    statusIcon,
    statusLabel,
    transitionsTo,
    typeIcon,
    typeLabel,
    workflowFor,
} from '@/components/schema';
import { useKeys } from '@/components/keys';
import { lastView, returnTo } from '@/components/lastView';
import { MoveDialog, ParentInput, type PendingMove } from '@/components/WorkItemDialogs';
import { Button } from '@/components/ui/button';
import { MultiPicker } from '@/components/ui/combobox';
import { ConfirmDialog } from '@/components/ui/dialog';
import { Field as Row } from '@/components/ui/field';
import { focusRing, heading } from '@/components/ui/styles';
import { LongText } from '@/components/LongText';
import { toast } from '@/components/ui/toast';
import { Tip } from '@/components/ui/tooltip';
import type { Command, Json, Schema, Shell, WorkItem, WorkItemRef } from '@/types';
import { FieldEditor } from '@/components/FieldEditor';
import { Children, type ChildrenPage } from '@/components/WorkItemChildren';
import { WorkItemLink } from '@/components/WorkItemLink';
import { Links, type FieldLinks } from '@/components/WorkItemLinks';
import { History, type HistoryPage } from '@/components/WorkItemHistory';
import { CommandDialog } from '@/components/WorkItemDialogs';

interface Props extends Shell {
    schema: Schema;
    item: WorkItem;
    computed: Record<string, { value: unknown; error?: string }>;
    // Changes, newest first, and the work items their diffs name.
    history: HistoryPage;
    childItems: ChildrenPage;
    links: FieldLinks[];
    tags: string[];
}

export default function Show({ schema, item, computed, history, childItems, links, tags, ...shell }: Props) {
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
    const keys = useMemo(
        () => ({ Escape: () => (from ? returnTo(base, from.name, back, item.id) : router.visit(back)) }),
        [base, from, back, item.id],
    );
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
    // Fields of several work items are listed under the description instead.
    const fields = fieldsFor(schema, item.type, item.status).filter((f) => f.kind !== 'work_item' || !f.multiple);

    return (
        <AppShell
            trail={
                item.parent
                    ? [
                          {
                              label: item.parent.key,
                              icon: typeIcon(schema, item.parent.type ?? ''),
                              href: parentUrl,
                              item: item.parent,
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
            titleIcon={typeIcon(schema, item.type)}
            tab={`${item.key} ${item.title}`}
            commands={[
                {
                    label: item.key,
                    items: [
                        ...(canEdit && wf
                            ? [
                                  ...actionsFrom(wf, item.status).map(({ transition, to }) => ({
                                      label: transition.label,
                                      icon: transition.icon || ArrowRight,
                                      onSelect: () => move(to, transition.name),
                                  })),
                                  ...wf.statuses
                                      .filter((st) => transitionsTo(wf, item.status, st.name).some((t) => !t.name))
                                      .map((st) => ({
                                          label: `Move to ${st.label}`,
                                          icon: st.icon || ArrowRight,
                                          onSelect: () => move(st.name),
                                      })),
                                  ...commands.map((c) => ({
                                      label: c.input ? `${c.name}…` : c.name,
                                      icon: c.icon || Play,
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
                              icon: c.icon || Play,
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
            <fieldset disabled={!canEdit} className="contents">
                <div className="grid min-h-full min-w-0 grid-cols-[minmax(0,1fr)] md:grid-cols-[minmax(0,1fr)_auto] md:grid-rows-[auto_1fr]">
                    <section className="flex w-full max-w-3xl min-w-0 flex-col gap-5 p-4">
                        <div className="flex flex-col gap-1">
                            <span className="flex items-center gap-1.5 text-mute">
                                <Icon icon={typeIcon(schema, item.type)} />
                                {typeLabel(schema, item.type)}
                            </span>
                            <Title
                                key={`title-${item.title}`}
                                title={item.title}
                                onSave={(title, reset) =>
                                    save({ title }, undefined, (err) => {
                                        if (err.change) reset();
                                    })
                                }
                            />
                            {errors.title && <p className="text-danger">{errors.title}</p>}
                        </div>

                        <div className="flex flex-wrap items-center gap-2">
                            <span className="flex h-control items-center gap-1.5 bg-line px-3 font-semibold">
                                <span className="sr-only">Status: </span>
                                <Icon icon={statusIcon(schema, item.type, item.status)} className="text-mute" />
                                {statusLabel(schema, item.type, item.status)}
                            </span>
                            {wf &&
                                actionsFrom(wf, item.status).map(({ transition, to }) => (
                                    <Button key={`${transition.name}-${to}`} onClick={() => move(to, transition.name)}>
                                        <Icon icon={transition.icon} className="text-mute" />
                                        {transition.label}
                                    </Button>
                                ))}
                            {wf &&
                                wf.statuses
                                    .filter((st) => transitionsTo(wf, item.status, st.name).some((t) => !t.name))
                                    .map((st) => (
                                        <Button key={st.name} onClick={() => move(st.name)}>
                                            <Icon icon={st.icon} className="text-mute" />
                                            Move to {st.label}
                                        </Button>
                                    ))}
                            {commands.length > 0 && <span aria-hidden="true" className="mx-1 h-4 w-px bg-line" />}
                            {commands.map((c) => {
                                const button = (
                                    <Button onClick={() => (c.input ? setRunning(c) : run(c.name))}>
                                        <Icon icon={c.icon || Play} className="text-mute" />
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

                        <Children key={item.id} schema={schema} item={item} page={childItems} base={base} />
                        <Links key={`links-${item.id}`} schema={schema} item={item} links={links} base={base} />
                    </section>

                    <aside className="flex flex-col gap-3 border-line p-4 max-md:border-y md:row-span-2 md:w-80 md:border-l lg:w-96">
                        {hasParent && (
                            <Row row label="Parent" icon={fieldIcon(schema, 'parent')} error={errors.parent}>
                                <ParentInput
                                    type={item.type}
                                    known={item.parent ? [item.parent] : []}
                                    value={item.parent ? String(item.parent.id) : null}
                                    onChange={(v) => save(v ? { parent_id: Number(v) } : { remove_parent: true })}
                                />
                                <OpenItems items={refsOf(item.parent)} base={base} />
                            </Row>
                        )}
                        {fields.map((f) =>
                            f.kind === 'computed' ? (
                                <Row row key={f.name} label={f.label} icon={fieldIcon(schema, f.name)}>
                                    <span className={`py-1.5 ${computed[f.name]?.error ? 'text-danger' : ''}`}>
                                        {computed[f.name]?.error ?? (showValue(f, computed[f.name]?.value) || '—')}
                                    </span>
                                </Row>
                            ) : (
                                <Row
                                    key={f.name}
                                    row={!(f.kind === 'text' && f.multiline)}
                                    label={f.label + (f.required ? ' *' : '')}
                                    icon={fieldIcon(schema, f.name)}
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
                                        <>
                                            <FieldEditor field={f} item={item} save={save} />
                                            {f.kind === 'work_item' && (
                                                <OpenItems items={refsOf(item.fields[f.name])} base={base} />
                                            )}
                                        </>
                                    )}
                                </Row>
                            ),
                        )}
                        <Row row label="Tags" icon={fieldIcon(schema, 'tags')} error={errors.tags}>
                            <MultiPicker
                                label="Tags"
                                create
                                placeholder="Add a tag…"
                                options={[...new Set([...tags, ...item.tags])].map((t) => ({ value: t, label: t }))}
                                value={item.tags}
                                onChange={(next) => save({ tags: next })}
                            />
                        </Row>
                    </aside>

                    <section className="flex w-full max-w-3xl min-w-0 flex-col gap-5 p-4">
                        <h2 className={`border-b border-line pb-1 ${heading}`}>Activity</h2>
                        <History schema={schema} item={item} history={history} base={base} />
                    </section>
                </div>
            </fieldset>

            <MoveDialog
                move={pending}
                onClose={() => setPending(null)}
                schema={schema}
                items={known}
                tags={tags}
                action={() => `${url}/moves`}
            />
        </AppShell>
    );
}

/** The title, edited in place. It wraps: the text under the text area gives it its height. */
function Title({ title, onSave }: { title: string; onSave: (title: string, reset: () => void) => void }) {
    const [value, setValue] = useState(title);
    const cancelled = useRef(false);
    const text =
        'col-start-1 row-start-1 px-1 py-1 text-xl leading-tight font-semibold whitespace-pre-wrap wrap-anywhere';
    return (
        <div className="-mx-1 grid">
            <span aria-hidden="true" className={`invisible ${text}`}>
                {value || ' '}
            </span>
            <textarea
                aria-label="Title"
                rows={1}
                className={`w-full resize-none overflow-hidden bg-transparent ${text} ${focusRing}`}
                value={value}
                onChange={(e) => setValue(e.target.value.replace(/\s*\n\s*/g, ' '))}
                onBlur={() => {
                    if (cancelled.current) setValue(title);
                    else if (value !== title) onSave(value, () => setValue(title));
                    cancelled.current = false;
                }}
                onKeyDown={(e) => {
                    if (e.nativeEvent.isComposing || (e.key !== 'Enter' && e.key !== 'Escape')) return;
                    e.preventDefault();
                    cancelled.current = e.key === 'Escape';
                    e.currentTarget.blur();
                }}
            />
        </div>
    );
}

// Links to the work items a field holds, under its input.
function OpenItems({ items, base }: { items: WorkItemRef[]; base: string }) {
    return items.map((t) => (
        <WorkItemLink
            key={t.id}
            item={t}
            base={base}
            className={`-mx-1 flex items-center gap-1 self-start px-1 text-meta text-mute hover:bg-soft hover:text-fg ${focusRing}`}
        >
            Open {t.key}
            <ArrowUpRight size={12} aria-hidden="true" />
        </WorkItemLink>
    ));
}
