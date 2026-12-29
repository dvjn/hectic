import { router } from '@inertiajs/react';
import { Search, X } from 'lucide-react';
import { Toggle, ToggleGroup } from '@ui-sdk/react/toggle';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useKeys } from '@/components/keys';
import { Button, buttonClass, Kbd } from '@/components/ui/button';
import { PickerButton } from '@/components/ui/combobox';
import { TextInput } from '@/components/ui/field';
import type { Option } from '@/components/ui/select';
import { usePeopleSearch } from '@/components/useWorkItemSearch';
import type { Schema, UserRef } from '@/types';

/** What the filter bar narrows a view by, as the server read it from the URL. */
export interface Bar {
    fields: string[];
    values: Record<string, string[]>;
    q: string;
    people: UserRef[];
    /** The quick filters the view offers, and the names of those that are on. */
    filters: { name: string; label: string }[];
    on: string[];
}

/** The footer key that focuses the bar's search. */
export const barKey: [string, string] = ['/', 'search'];

// Params that say how much of a view is loaded; a narrower view starts over.
const paging = ['rows', 'after', 'section', 'lane', 'column'];

/** A query string with its commas left readable: `?status=todo,doing`. */
export const queryString = (params: URLSearchParams) => {
    const s = params.toString().replace(/%2C/gi, ',');
    return s ? `?${s}` : '';
};

/** The bar's params, to carry over to another address of the same view. */
export function barParams(bar: Bar, params = new URLSearchParams()) {
    for (const name of bar.fields) {
        const values = bar.values[name];
        if (values?.length) params.set(name, values.join(','));
    }
    if (bar.q) params.set('q', bar.q);
    if (bar.on.length) params.set('filters', bar.on.join(','));
    return params;
}

function visit(bar: Bar, values: Record<string, string[]>, q: string, on: string[], replace = false) {
    const params = new URLSearchParams(window.location.search);
    for (const k of [...paging, ...bar.fields, 'q', 'filters']) params.delete(k);
    barParams({ ...bar, values, q, on }, params);
    router.get(
        window.location.pathname + queryString(params),
        {},
        { preserveState: true, preserveScroll: true, replace },
    );
}

/** Whether the bar narrows the view at all. */
export const narrowed = (bar: Bar) => barParams(bar).size > 0;

export const clearBar = (bar: Bar) => visit(bar, {}, '', []);

/**
 * Narrows a view by its fields' values, by text in the title or key, and by
 * the view's quick filters, on top of its query. The URL holds it, so
 * links, back and forward work. `total` is how many work items a list has left.
 */
export function FilterBar({ bar, schema, total }: { bar: Bar; schema: Schema; total?: number }) {
    const [values, setValues] = useState(bar.values);
    const [on, setOn] = useState(bar.on);
    const held = JSON.stringify([bar.values, bar.on]);
    useEffect(() => {
        setValues(bar.values);
        setOn(bar.on);
    }, [held]);
    const set = (name: string, next: string[]) => {
        const all = { ...values, [name]: next };
        if (!next.length) delete all[name];
        setValues(all);
        visit(bar, all, bar.q, on);
    };
    const anything = Object.keys(values).length > 0 || bar.q !== '' || on.length > 0;

    return (
        <div className="flex flex-none items-center gap-2 overflow-x-auto border-b border-line p-2 [scrollbar-width:none]">
            <TextFilter bar={bar} values={values} on={on} />
            {bar.fields.map((name) => (
                <FieldFilter
                    key={name}
                    name={name}
                    schema={schema}
                    people={bar.people}
                    value={values[name] ?? []}
                    onChange={(next) => set(name, next)}
                />
            ))}
            {bar.filters.length > 0 && (
                <ToggleGroup
                    multiple
                    aria-label="Quick filters"
                    value={on}
                    onValueChange={(next: string[]) => {
                        setOn(next);
                        visit(bar, values, bar.q, next);
                    }}
                    className="flex flex-none items-center gap-2"
                >
                    {bar.filters.map((f) => (
                        <Toggle
                            key={f.name}
                            value={f.name}
                            className={`${buttonClass()} data-pressed:border-accent data-pressed:bg-accent-soft`}
                        >
                            {f.label}
                        </Toggle>
                    ))}
                </ToggleGroup>
            )}
            {anything && (
                <Button
                    variant="ghost"
                    className="flex-none"
                    onClick={() => {
                        setValues({});
                        setOn([]);
                        clearBar(bar);
                    }}
                >
                    <X size={14} aria-hidden="true" />
                    Clear
                </Button>
            )}
            {total !== undefined && (
                <span className="ml-auto flex-none px-2 text-mute">
                    {total} {total === 1 ? 'item' : 'items'}
                </span>
            )}
        </div>
    );
}

// Applies what's typed once typing pauses, replacing the history entry rather
// than adding one per pause.
function TextFilter({ bar, values, on }: { bar: Bar; values: Record<string, string[]>; on: string[] }) {
    const [text, setText] = useState(bar.q);
    const input = useRef<HTMLInputElement>(null);
    useEffect(() => {
        if (document.activeElement !== input.current) setText(bar.q);
    }, [bar.q]);
    const want = text.trim();
    useEffect(() => {
        if (want === bar.q) return;
        const timer = setTimeout(() => visit(bar, values, want, on, true), 250);
        return () => clearTimeout(timer);
    }, [want, bar.q, values, on]);
    useKeys(useMemo(() => ({ '/': () => input.current?.focus() }), []));
    return (
        <div className="relative w-48 flex-none">
            <Search size={14} aria-hidden="true" className="pointer-events-none absolute top-2.25 left-2 text-mute" />
            <TextInput
                ref={input}
                type="search"
                aria-label="Search title or key"
                aria-keyshortcuts="/"
                placeholder="Search…"
                value={text}
                onChange={(e) => setText(e.target.value)}
                onKeyDown={(e) => {
                    if (e.key !== 'Escape') return;
                    setText('');
                    e.currentTarget.blur();
                }}
                className="pr-8 pl-7 [&::-webkit-search-cancel-button]:hidden"
            />
            <span className="pointer-events-none absolute top-1.5 right-2 max-md:hidden">
                <Kbd>/</Kbd>
            </span>
        </div>
    );
}

const none: Option = { value: 'none', label: 'None' };

function FieldFilter({
    name,
    schema,
    people,
    value,
    onChange,
}: {
    name: string;
    schema: Schema;
    people: UserRef[];
    value: string[];
    onChange: (next: string[]) => void;
}) {
    const field = schema.fields.find((f) => f.name === name);
    if (field?.kind === 'user') {
        return <UserFilter label={field.label} people={people} value={value} onChange={onChange} />;
    }
    let label = field?.label ?? '';
    let options: Option[] = [];
    if (name === 'status') {
        label = 'Status';
        const seen = new Set<string>();
        for (const w of schema.workflows) {
            for (const s of w.statuses) {
                if (seen.has(s.name)) continue;
                seen.add(s.name);
                options.push({ value: s.name, label: s.label });
            }
        }
    } else if (name === 'type') {
        label = 'Type';
        options = schema.types.map((t) => ({ value: t.name, label: t.label }));
    } else if (field) {
        options = [...field.options.map((o) => ({ value: o.name, label: o.label })), none];
    }
    return (
        <PickerButton
            text={summary(label, value, options)}
            label={label}
            options={options}
            value={value}
            onChange={onChange}
        />
    );
}

// Me, None and the people chosen come first; what's typed searches the
// workspace's members on the server.
function UserFilter({
    label,
    people,
    value,
    onChange,
}: {
    label: string;
    people: UserRef[];
    value: string[];
    onChange: (next: string[]) => void;
}) {
    const search = usePeopleSearch();
    const seen = useRef(new Map<string, UserRef>());
    for (const u of [...people, ...search.items]) seen.current.set(u.handle, u);
    const typed = search.query.trim().toLowerCase();
    const option = (u: UserRef): Option => ({ value: u.handle, label: `${u.name} @${u.handle}` });
    const options = [
        ...[{ value: 'me', label: 'Me' }, none].filter((o) => o.label.toLowerCase().includes(typed)),
        ...(typed
            ? []
            : value.flatMap((h) =>
                  h === 'me' || h === 'none' ? [] : [option(seen.current.get(h) ?? { id: 0, handle: h, name: h })],
              )),
        ...search.items.filter((u) => typed || !value.includes(u.handle)).map(option),
    ];
    const short = (v: string) => (v === 'me' ? 'Me' : v === 'none' ? 'None' : (seen.current.get(v)?.name ?? `@${v}`));
    return (
        <PickerButton
            text={summary(
                label,
                value,
                value.map((v) => ({ value: v, label: short(v) })),
            )}
            label={label}
            options={options}
            value={value}
            onChange={onChange}
            search={search}
        />
    );
}

// "Status" with nothing chosen, "Status: To Do, Doing", or "Status: 3" once
// the names run long.
function summary(label: string, value: string[], options: Option[]) {
    if (!value.length) return label;
    const names = value.map((v) => options.find((o) => o.value === v)?.label ?? v).join(', ');
    return `${label}: ${names.length > 24 ? value.length : names}`;
}
