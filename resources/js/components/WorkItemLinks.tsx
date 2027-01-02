import { router, useForm } from '@inertiajs/react';
import { Plus, X } from 'lucide-react';
import { useState } from 'react';

import { useCan } from '@/components/access';
import { refOptions } from '@/components/FieldInput';
import { type IconSource, Named } from '@/components/Icon';
import { fieldIcon, fieldsFor } from '@/components/schema';
import { Button, IconButton } from '@/components/ui/button';
import { Picker } from '@/components/ui/combobox';
import { Field } from '@/components/ui/field';
import { Select } from '@/components/ui/select';
import { heading } from '@/components/ui/styles';
import { toast } from '@/components/ui/toast';
import { useWorkItemSearch } from '@/components/useWorkItemSearch';
import { WorkItemRows, type WorkItemRow } from '@/components/WorkItemRows';

import type { Field as SchemaField, Schema, WorkItem } from '@/types';

// The work items one of the page's work item's fields holds.
export interface FieldLinks {
    field: string;
    items: WorkItemRow[];
}

const shown = 50;

/** The work items this one's fields of several hold, a list for each field that has any. */
export function Links({
    schema,
    item,
    links,
    base,
}: {
    schema: Schema;
    item: WorkItem;
    links: FieldLinks[];
    base: string;
}) {
    const canEdit = useCan('editor');
    const [adding, setAdding] = useState(false);
    const fields = fieldsFor(schema, item.type, item.status).filter((f) => f.kind === 'work_item' && f.multiple);
    const canAdd = canEdit && fields.length > 0;
    if (!canAdd && links.length === 0) return null;

    const url = `${base}/items/${item.key}/links`;
    const total = links.reduce((n, l) => n + l.items.length, 0);
    return (
        <div className="flex flex-col">
            <div className="box-content flex h-control items-center gap-2 border-b border-line pb-2">
                <h2 className={heading}>Links</h2>
                {total > 0 && <span className="text-meta text-mute">{total}</span>}
                {canAdd && !adding && (
                    <Button className="ml-auto" onClick={() => setAdding(true)}>
                        <Plus size={14} aria-hidden="true" className="text-mute" />
                        Add Link
                    </Button>
                )}
            </div>
            {adding && <AddLink schema={schema} fields={fields} url={url} onClose={() => setAdding(false)} />}
            {links.map((l) => (
                <LinkList
                    key={l.field}
                    label={schema.fields.find((f) => f.name === l.field)?.label ?? l.field}
                    icon={fieldIcon(schema, l.field)}
                    schema={schema}
                    items={l.items}
                    base={base}
                    url={canEdit ? `${url}/${l.field}` : undefined}
                />
            ))}
        </div>
    );
}

function LinkList({
    label,
    icon,
    schema,
    items,
    base,
    url,
}: {
    label: string;
    icon?: IconSource;
    schema: Schema;
    items: WorkItemRow[];
    base: string;
    // Where a link is removed, for someone who can.
    url?: string;
}) {
    const [all, setAll] = useState(false);
    const remove = (t: WorkItemRow) =>
        router.delete(`${url}/${t.id}`, {
            preserveScroll: true,
            onError: (e) => toast.error(`Couldn't remove ${t.key}`, { description: Object.values(e).join(' ') }),
        });
    return (
        <section className="flex flex-col pt-2">
            <h3 className="text-mute">
                <Named icon={icon}>{label}</Named>
            </h3>
            <WorkItemRows
                label={label}
                schema={schema}
                items={all ? items : items.slice(0, shown)}
                base={base}
                action={
                    url
                        ? (t) => (
                              <IconButton label={`Remove ${t.key} from ${label}`} onClick={() => remove(t)}>
                                  <X size={14} aria-hidden="true" />
                              </IconButton>
                          )
                        : undefined
                }
            />
            {!all && items.length > shown && (
                <Button onClick={() => setAll(true)} className="mt-2 self-start">
                    Show All
                </Button>
            )}
        </section>
    );
}

function AddLink({
    schema,
    fields,
    url,
    onClose,
}: {
    schema: Schema;
    fields: SchemaField[];
    url: string;
    onClose: () => void;
}) {
    const form = useForm({ field: fields[0].name, item: null as number | null });
    const errors = form.errors as Record<string, string>;
    const search = useWorkItemSearch(`field:${form.data.field}`);
    const [picked, setPicked] = useState<{ value: string; label: string }[]>([]);
    const options = refOptions(search.items);
    const pick = (v: string | null) => {
        setPicked(options.filter((o) => o.value === v));
        form.setData('item', v === null ? null : Number(v));
    };

    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        if (form.processing) return;
        form.post(url, { preserveScroll: true, onSuccess: onClose });
    };

    return (
        <form onSubmit={submit} className="flex flex-wrap items-start gap-2 border-b border-line py-3">
            {fields.length > 1 && (
                <div className="w-full md:w-48">
                    <Field label="Link">
                        <Select
                            options={fields.map((f) => ({ value: f.name, label: f.label, icon: f.icon }))}
                            value={form.data.field}
                            onChange={(v) => {
                                if (!v) return;
                                // Each field takes work items of its own types.
                                setPicked([]);
                                form.setData({ field: v, item: null });
                                form.clearErrors();
                            }}
                        />
                    </Field>
                </div>
            )}
            <div className="min-w-0 flex-1 max-md:basis-full">
                <Field
                    label={fields.length > 1 ? 'Work item' : fields[0].label}
                    icon={fields.length > 1 ? undefined : fieldIcon(schema, fields[0].name)}
                    error={errors[`fields.${form.data.field}`] ?? errors.change}
                >
                    <Picker
                        key={form.data.field}
                        search={search}
                        options={options}
                        selected={picked}
                        value={form.data.item === null ? null : String(form.data.item)}
                        onChange={pick}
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
