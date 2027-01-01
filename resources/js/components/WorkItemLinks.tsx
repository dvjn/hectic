import { router, useForm } from '@inertiajs/react';
import { Plus, X } from 'lucide-react';
import { useState } from 'react';

import { useCan } from '@/components/access';
import { refOptions } from '@/components/FieldInput';
import { Button, IconButton } from '@/components/ui/button';
import { Picker } from '@/components/ui/combobox';
import { Field } from '@/components/ui/field';
import { Select } from '@/components/ui/select';
import { heading } from '@/components/ui/styles';
import { toast } from '@/components/ui/toast';
import { useWorkItemSearch } from '@/components/useWorkItemSearch';
import { WorkItemRows, type WorkItemRow } from '@/components/WorkItemRows';

import type { Schema, WorkItem } from '@/types';

// A link, labelled as it reads from the page's work item.
export interface ItemLink {
    id: number;
    label: string;
    item: WorkItemRow;
}

/** The work items this one is linked to, by how they relate. */
export function Links({
    schema,
    item,
    links,
    base,
}: {
    schema: Schema;
    item: WorkItem;
    links: ItemLink[];
    base: string;
}) {
    const canEdit = useCan('editor');
    const [adding, setAdding] = useState(false);
    const canAdd = canEdit && schema.links.length > 0;
    if (!canAdd && links.length === 0) return null;

    const url = `${base}/items/${item.key}/links`;
    const labels = [...new Set(links.map((l) => l.label))];
    const remove = (l: ItemLink) =>
        router.delete(`${url}/${l.id}`, {
            preserveScroll: true,
            onError: (e) =>
                toast.error(`Couldn't remove the link to ${l.item.key}`, { description: Object.values(e).join(' ') }),
        });

    return (
        <div className="flex flex-col">
            <div className="box-content flex h-control items-center gap-2 border-b border-line pb-2">
                <h2 className={heading}>Links</h2>
                {links.length > 0 && <span className="text-meta text-mute">{links.length}</span>}
                {canAdd && !adding && (
                    <Button className="ml-auto" onClick={() => setAdding(true)}>
                        <Plus size={14} aria-hidden="true" className="text-mute" />
                        Add Link
                    </Button>
                )}
            </div>
            {adding && <AddLink schema={schema} url={url} onClose={() => setAdding(false)} />}
            {labels.map((label) => {
                const of = links.filter((l) => l.label === label);
                return (
                    <section key={label} className="flex flex-col pt-2">
                        <h3 className="text-mute">{label}</h3>
                        <WorkItemRows
                            label={label}
                            schema={schema}
                            items={of.map((l) => l.item)}
                            base={base}
                            action={
                                canEdit
                                    ? (t) => (
                                          <IconButton
                                              label={`Remove Link to ${t.key}`}
                                              onClick={() => remove(of.find((l) => l.item.id === t.id)!)}
                                          >
                                              <X size={14} aria-hidden="true" />
                                          </IconButton>
                                      )
                                    : undefined
                            }
                        />
                    </section>
                );
            })}
        </div>
    );
}

function AddLink({ schema, url, onClose }: { schema: Schema; url: string; onClose: () => void }) {
    // Each way a link reads is a choice of its own: "Blocks" and "Blocked By".
    const ways = schema.links.flatMap((k) => [
        { value: k.name, label: k.label },
        ...(k.inverse ? [{ value: `${k.name}:inverse`, label: k.inverse }] : []),
    ]);
    const form = useForm({ way: ways[0].value, item: null as number | null });
    const errors = form.errors as Record<string, string>;
    const search = useWorkItemSearch('link');
    const [picked, setPicked] = useState<{ value: string; label: string }[]>([]);
    const options = refOptions(search.items);

    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        if (form.processing) return;
        form.transform(({ way, item }) => {
            const [link, inverse] = way.split(':');
            return { link, inverse: inverse !== undefined, item: item ?? 0 };
        });
        form.post(url, { preserveScroll: true, onSuccess: onClose });
    };

    return (
        <form onSubmit={submit} className="flex flex-wrap items-start gap-2 border-b border-line py-3">
            {ways.length > 1 && (
                <div className="w-full md:w-48">
                    <Field label="Link" error={errors.link}>
                        <Select options={ways} value={form.data.way} onChange={(v) => v && form.setData('way', v)} />
                    </Field>
                </div>
            )}
            <div className="min-w-0 flex-1 max-md:basis-full">
                <Field label="Work item" error={errors.item ?? (ways.length > 1 ? undefined : errors.link)}>
                    <Picker
                        search={search}
                        options={options}
                        selected={picked}
                        value={form.data.item === null ? null : String(form.data.item)}
                        onChange={(v) => {
                            setPicked(options.filter((o) => o.value === v));
                            form.setData('item', v === null ? null : Number(v));
                        }}
                    />
                </Field>
            </div>
            <div className="flex gap-2 md:mt-6">
                <Button type="submit" variant="primary" disabled={form.processing || form.data.item === null}>
                    Add
                </Button>
                <Button onClick={onClose}>Cancel</Button>
            </div>
        </form>
    );
}
