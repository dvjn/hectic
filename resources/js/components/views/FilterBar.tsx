import { router } from '@inertiajs/react';
import { Listbox, ListboxItem, ListboxItemIndicator } from '@ui-sdk/react/listbox';
import { Popover, PopoverContent, PopoverTrigger } from '@ui-sdk/react/popover';
import { Toggle, ToggleGroup } from '@ui-sdk/react/toggle';
import { Check, ChevronDown, Search as SearchIcon, X } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { showValue } from '@/components/FieldInput';
import { Icon, type IconSource } from '@/components/Icon';
import { useKeys } from '@/components/keys';
import { fieldIcon } from '@/components/schema';
import { Button, buttonClass, Kbd } from '@/components/ui/button';
import { PickerButton, type Search } from '@/components/ui/combobox';
import { Field as FormField, TextInput } from '@/components/ui/field';
import { DateField, NumberField } from '@/components/ui/inputs';
import { Menu } from '@/components/ui/menu';
import type { Option } from '@/components/ui/select';
import { clearClass, fade, item, popup } from '@/components/ui/styles';
import { useHeldSearch, usePeopleSearch, useWorkItemSearch } from '@/components/useWorkItemSearch';
import type { Field, Schema, UserRef, WorkItemRef } from '@/types';

/** What the filter bar narrows a view by, as the server read it from the URL. */
export interface Bar {
    fields: string[];
    /** Those of the fields under More until used. */
    more: string[];
    values: Record<string, string[]>;
    q: string;
    people: UserRef[];
    items: WorkItemRef[];
    /** The quick filters the view offers, and the names of those that are on. */
    filters: { name: string; label: string; icon: string }[];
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
    const [added, setAdded] = useState<string[]>([]);
    const held = JSON.stringify([bar.values, bar.on]);
    useEffect(() => {
        setValues(bar.values);
        setOn(bar.on);
    }, [held]);
    const set = (name: string, next: string[], replace = false) => {
        const all = { ...values, [name]: next };
        if (!next.length) delete all[name];
        setValues(all);
        // One from More stays on the bar, and open, once it's empty.
        if (bar.more.includes(name) && !added.includes(name)) setAdded([...added, name]);
        visit(bar, all, bar.q, on, replace);
    };
    const more = bar.more.filter((name) => !values[name] && !added.includes(name));
    const anything = Object.keys(values).length > 0 || bar.q !== '' || on.length > 0;

    return (
        <div className="flex flex-none items-center gap-2 overflow-x-auto border-b border-line p-2 [scrollbar-width:none] md:flex-wrap">
            <TextFilter bar={bar} values={values} on={on} />
            {bar.fields
                .filter((name) => !more.includes(name))
                .map((name) => (
                    <FieldFilter
                        key={name}
                        name={name}
                        schema={schema}
                        bar={bar}
                        value={values[name] ?? []}
                        onChange={(next, replace) => set(name, next, replace)}
                        defaultOpen={added.at(-1) === name}
                    />
                ))}
            {more.length > 0 && (
                <Menu
                    trigger={
                        <button type="button" className={`${buttonClass('ghost')} flex-none`}>
                            More
                            <ChevronDown size={14} aria-hidden="true" />
                        </button>
                    }
                    actions={more.map((name) => ({
                        label: fieldLabel({ name, schema }),
                        icon: fieldIcon(schema, name),
                        onSelect: () => setAdded([...added, name]),
                    }))}
                />
            )}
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
                            <Icon icon={f.icon} className="text-mute" />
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
                        setAdded([]);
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
            <SearchIcon
                size={14}
                aria-hidden="true"
                className="pointer-events-none absolute top-2.25 left-2 text-mute"
            />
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

interface FilterProps {
    label: string;
    icon?: IconSource;
    value: string[];
    onChange: (next: string[], replace?: boolean) => void;
    /** Opens as it appears, when it was just picked from More. */
    defaultOpen?: boolean;
}

function FieldFilter({ name, schema, bar, ...rest }: Omit<FilterProps, 'label' | 'icon'> & FieldOf & { bar: Bar }) {
    const field = schema.fields.find((f) => f.name === name);
    const props = { ...rest, label: fieldLabel({ name, schema }), icon: fieldIcon(schema, name) };
    if (name === 'parent' || field?.kind === 'work_item') {
        return <WorkItemFilter {...props} name={name} items={bar.items} />;
    }
    if (name === 'tags' || field?.kind === 'list') return <HeldFilter {...props} name={name} />;
    if (field?.kind === 'user') return <UserFilter {...props} people={bar.people} />;
    if (field?.kind === 'date' || field?.kind === 'number') return <RangeFilter {...props} field={field} />;
    const options =
        name === 'status'
            ? statusOptions(schema)
            : name === 'type'
              ? schema.types.map((t) => ({ value: t.name, label: t.label, icon: t.icon }))
              : [...(field?.options ?? []).map((o) => ({ value: o.name, label: o.label, icon: o.icon })), none];
    return (
        <PickerButton
            {...props}
            text={summary(
                props.label,
                props.value.map((v) => options.find((o) => o.value === v)?.label ?? v),
            )}
            options={options}
        />
    );
}

interface FieldOf {
    name: string;
    schema: Schema;
}

function fieldLabel({ name, schema }: FieldOf) {
    const own: Record<string, string> = { status: 'Status', type: 'Type', tags: 'Tags', parent: 'Parent' };
    return own[name] ?? schema.fields.find((f) => f.name === name)?.label ?? name;
}

function statusOptions(schema: Schema) {
    const seen = new Map<string, Option>();
    for (const s of schema.workflows.flatMap((w) => w.statuses)) {
        if (!seen.has(s.name)) seen.set(s.name, { value: s.name, label: s.label, icon: s.icon });
    }
    return [...seen.values()];
}

/** `short` is what the button calls it, where that's not its label. */
type Choice = Option & { short?: string };

// The fixed choices and those chosen come first; what's typed searches the
// server. `known` names chosen values, and `name` the ones nothing does.
function SearchFilter({
    label,
    icon,
    value,
    onChange,
    defaultOpen,
    search,
    found,
    fixed = [none],
    known = [],
    name = (v) => v,
}: FilterProps & {
    search: Search;
    found: Choice[];
    fixed?: Choice[];
    known?: Choice[];
    name?: (value: string) => string;
}) {
    const seen = useRef(new Map<string, Choice>());
    for (const c of [...fixed, ...known, ...found]) seen.current.set(c.value, c);
    const choice = (v: string): Choice => seen.current.get(v) ?? { value: v, label: name(v) };
    const typed = search.query.trim().toLowerCase();
    const options = [
        ...fixed.filter((c) => c.label.toLowerCase().includes(typed)),
        ...(typed ? [] : value.filter((v) => !fixed.some((c) => c.value === v)).map(choice)),
        ...found.filter((c) => typed || !value.includes(c.value)),
    ];
    return (
        <PickerButton
            text={summary(
                label,
                value.map(choice).map((c) => c.short ?? c.label),
            )}
            icon={icon}
            label={label}
            options={options}
            value={value}
            onChange={onChange}
            search={search}
            defaultOpen={defaultOpen}
        />
    );
}

const meOrNone: Option[] = [{ value: 'me', label: 'Me' }, none];

function UserFilter({ people, ...props }: FilterProps & { people: UserRef[] }) {
    const search = usePeopleSearch();
    const choice = (u: UserRef) => ({ value: u.handle, label: `${u.name} @${u.handle}`, short: u.name });
    return (
        <SearchFilter
            {...props}
            search={search}
            fixed={meOrNone}
            known={people.map(choice)}
            found={search.items.map(choice)}
            name={(handle) => `@${handle}`}
        />
    );
}

function WorkItemFilter({ name, items, ...props }: FilterProps & { name: string; items: WorkItemRef[] }) {
    const search = useWorkItemSearch(`filter:${name}`);
    const choice = (t: WorkItemRef) => ({
        value: t.key,
        label: `${t.key} ${t.title}`,
        short: t.key,
        icon: t.icon,
    });
    return <SearchFilter {...props} search={search} known={items.map(choice)} found={search.items.map(choice)} />;
}

function HeldFilter({ name, ...props }: FilterProps & { name: string }) {
    const search = useHeldSearch(name);
    // A value is the text with a backslash before what would read otherwise.
    return <SearchFilter {...props} search={search} found={search.items} name={(v) => v.replace(/\\([^])/g, '$1')} />;
}

const days: Option[] = [
    { value: 'before-today', label: 'Before today' },
    { value: 'today', label: 'Today' },
    { value: 'next-7-days', label: 'Next 7 days' },
    { value: 'none', label: 'No date' },
];
const noValue: Option[] = [{ value: 'none', label: 'No value' }];

const anyRange = '..';
const isRange = (v: string) => v.includes(anyRange);

function rangeLabel(field: Field, range: string) {
    const numeric = field.kind === 'number';
    const ends = range.split(anyRange);
    const [from, to] = ends.map((v) => v && showValue(field, numeric ? Number(v) : v));
    if (from && to) {
        if (from === to) return from;
        if (numeric || ends[0] > ends[1]) return `${from} – ${to}`;
        const [first, last] = ends.map((v) => new Date(`${v}T00:00`));
        return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).formatRange(first, last);
    }
    if (numeric) return from ? `≥ ${from}` : `≤ ${to}`;
    return from ? `From ${from}` : `To ${to}`;
}

// A date or number: values by name to tick, and a range to type, which applies
// once typing pauses or the popup closes.
function RangeFilter({ label, icon, value, onChange, defaultOpen = false, field }: FilterProps & { field: Field }) {
    const numeric = field.kind === 'number';
    const options: Option[] = numeric ? noValue : days;
    const held = value.find(isRange) ?? anyRange;
    const [open, setOpen] = useState(false);
    const [range, setRange] = useState(held);
    const trigger = useRef<HTMLButtonElement>(null);
    const list = useRef<HTMLDivElement>(null);
    const [from, to] = range.split(anyRange);
    // A year reads 0002 after its first digit.
    const whole = numeric || ![from, to].some((d) => d.startsWith('0'));
    const names = value.filter((v) => !isRange(v));
    const apply = (next: string[], replace?: boolean) => {
        const kept = whole ? range : held;
        onChange(kept === anyRange ? next : [...next, kept], replace);
    };
    const pending = whole && range !== held;

    useEffect(() => setOpen(defaultOpen), []);
    useEffect(() => {
        if (!open) setRange(held);
    }, [held]);
    useEffect(() => {
        if (!pending) return;
        const timer = setTimeout(() => apply(names, true), 250);
        return () => clearTimeout(timer);
    }, [pending, range, value, onChange]);

    const ends = [
        { label: numeric ? 'Min' : 'From', value: from, set: (v: string) => `${v}..${to}` },
        { label: numeric ? 'Max' : 'To', value: to, set: (v: string) => `${from}..${v}` },
    ];
    const inputs = (
        <div
            className={`-mx-1 grid grid-cols-2 gap-2 border-line px-3 pt-2 pb-3 ${numeric ? 'mb-1 border-b' : 'mt-1 -mb-1 border-t'}`}
        >
            {ends.map((end) => (
                <FormField key={end.label} label={end.label}>
                    {numeric ? (
                        <NumberField
                            value={end.value ? Number(end.value) : null}
                            onChange={(v) => setRange(end.set(v === null ? '' : String(v)))}
                            integer={field.integer}
                        />
                    ) : (
                        <DateField value={end.value || null} onChange={(v) => setRange(end.set(v ?? ''))} />
                    )}
                </FormField>
            ))}
        </div>
    );
    return (
        <Popover
            presentation="auto"
            open={open}
            onOpenChange={(next) => {
                setOpen(next);
                if (next) return;
                if (pending) apply(names, true);
                else setRange(held);
            }}
        >
            <PopoverTrigger ref={trigger} className={`${buttonClass()} flex-none`}>
                <Icon icon={icon} className="text-mute" />
                <span className="max-w-72 truncate">
                    {summary(
                        label,
                        value.map((v) => options.find((o) => o.value === v)?.label ?? rangeLabel(field, v)),
                    )}
                </span>
                <ChevronDown size={14} aria-hidden="true" className="text-mute" />
            </PopoverTrigger>
            <PopoverContent
                aria-label={label}
                align="start"
                finalFocus={() => trigger.current}
                collisionPadding={16}
                className={`${popup} ${fade} w-64 data-[presentation=sheet]:w-full data-[presentation=sheet]:max-w-none`}
            >
                {numeric && inputs}
                <Listbox
                    ref={list}
                    multiple
                    aria-label={label}
                    value={names}
                    onValueChange={(next) => apply(next as string[])}
                    className="outline-none"
                >
                    {options.map((o) => (
                        <ListboxItem key={o.value} value={o.value} className={item}>
                            <span className="flex-1 truncate">{o.label}</span>
                            <ListboxItemIndicator className="text-accent-text">
                                <Check size={14} aria-hidden="true" />
                            </ListboxItemIndicator>
                        </ListboxItem>
                    ))}
                </Listbox>
                {!numeric && inputs}
                {value.length > 0 && (
                    <div className="-mx-1 mt-1 -mb-1 flex justify-end border-t border-line px-3 py-1">
                        <button
                            type="button"
                            onClick={() => {
                                setRange(anyRange);
                                onChange([]);
                                // The button goes away, and focus with it.
                                list.current?.focus();
                            }}
                            className={clearClass}
                        >
                            Clear
                        </button>
                    </div>
                )}
            </PopoverContent>
        </Popover>
    );
}

// "Status" with nothing chosen, "Status: To Do, Doing", or "Status: 3" once
// several names run long.
function summary(label: string, names: string[]) {
    if (!names.length) return label;
    const all = names.join(', ');
    return `${label}: ${names.length > 1 && all.length > 24 ? names.length : all}`;
}
