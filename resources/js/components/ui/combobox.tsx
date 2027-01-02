import { Check, ChevronDown, Plus, Search as SearchIcon, X } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import {
    Combobox,
    ComboboxChip,
    ComboboxChipRemove,
    ComboboxChips,
    ComboboxClear,
    ComboboxContent,
    ComboboxCreate,
    ComboboxEmpty,
    ComboboxGroup,
    ComboboxGroupLabel,
    ComboboxInput,
    ComboboxItem,
    ComboboxItemIndicator,
    ComboboxList,
    ComboboxTrigger,
    ComboboxValue,
} from '@ui-sdk/react/combobox';
import type { useAsyncOptions } from '@ui-sdk/react/async-options';
import { Icon, IconColumn, type IconSource } from '@/components/Icon';
import type { Option } from './select';
import { buttonClass } from './button';
import { clearClass, control, fade, focusRing, item, popup } from './styles';

/** A server search, from `useAsyncOptions`: the list shows its results as they are. */
export type Search = Pick<ReturnType<typeof useAsyncOptions<unknown>>, 'status' | 'query' | 'setQuery' | 'reload'>;

function Item({ o, lead = false }: { o: Option; lead?: boolean }) {
    return (
        <ComboboxItem value={o.value} label={o.label} className={item}>
            {lead && <IconColumn icon={o.icon} />}
            <span className="flex-1 truncate">{o.label}</span>
            <ComboboxItemIndicator className="text-accent-text">
                <Check size={14} aria-hidden="true" />
            </ComboboxItemIndicator>
        </ComboboxItem>
    );
}

function List({
    options,
    onCreate,
    search,
}: {
    options: Option[];
    onCreate?: (query: string) => void;
    search?: Search;
}) {
    const lead = options.some((o) => o.icon);
    const groups: { label: string; options: Option[] }[] = [];
    for (const o of options) {
        const last = groups.at(-1);
        if (o.group && last?.label === o.group) last.options.push(o);
        else if (o.group) groups.push({ label: o.group, options: [o] });
    }
    return (
        <ComboboxContent
            collisionPadding={16}
            className={`${popup} ${fade} max-h-(--available-height) min-w-(--anchor-width) overflow-auto`}
        >
            {!onCreate && (
                <ComboboxEmpty className="px-2 py-1.5 text-mute">
                    {search?.status === 'loading' ? 'Searching…' : 'Nothing matches.'}
                </ComboboxEmpty>
            )}
            <ComboboxList>
                {groups.map((g) => (
                    <ComboboxGroup key={g.label}>
                        <ComboboxGroupLabel className="px-2 pt-2 pb-1 text-meta text-mute">
                            {g.label}
                        </ComboboxGroupLabel>
                        {g.options.map((o) => (
                            <Item key={o.value} o={o} lead={lead} />
                        ))}
                    </ComboboxGroup>
                ))}
                {options
                    .filter((o) => !o.group)
                    .map((o) => (
                        <Item key={o.value} o={o} lead={lead} />
                    ))}
                {onCreate && (
                    <ComboboxCreate minLength={1} onCreate={(q) => onCreate(q.trim())} className={item}>
                        {(state) => (
                            <>
                                <Plus size={14} aria-hidden="true" className="text-mute" />
                                <span className="flex-1 truncate">Add “{state.query.trim()}”</span>
                            </>
                        )}
                    </ComboboxCreate>
                )}
            </ComboboxList>
        </ComboboxContent>
    );
}

// With a search, the server matches what's typed and the list shows its results
// as they are; opening the list loads the first ones.
function searching(search?: Search) {
    if (!search) return {};
    return {
        filter: false as const,
        status: search.status,
        onQueryChange: (q: string, details: { reason: string; composing?: boolean }) => {
            if (details.reason === 'input-change') search.setQuery(q, { composing: details.composing });
        },
        onOpenChange: (open: boolean) => {
            if (!open) return;
            if (search.query === '') search.reload();
            else search.setQuery('');
        },
    };
}

/** Search a long list and pick one, such as a person or a work item. */
export function Picker({
    options,
    value,
    onChange,
    placeholder = 'Search…',
    label,
    search,
    selected = [],
}: {
    options: Option[];
    value: string | null;
    onChange: (value: string | null) => void;
    placeholder?: string;
    label?: string;
    search?: Search;
    /** Labels for values the options may not hold, such as a search's current value. */
    selected?: Option[];
}) {
    const labelOf = (v: string) => [...options, ...selected].find((o) => o.value === v)?.label ?? v;
    return (
        <Combobox
            value={value}
            onValueChange={(v) => onChange((v as string | null) ?? null)}
            itemToLabel={labelOf}
            {...searching(search)}
        >
            <ComboboxInput aria-label={label} placeholder={placeholder} className={control} />
            <List options={options} search={search} />
        </Combobox>
    );
}

/** Search a long list and pick several, shown as chips. */
export function MultiPicker({
    options,
    value,
    onChange,
    placeholder = 'Add…',
    label,
    create = false,
    search,
    selected = [],
}: {
    options: Option[];
    value: string[];
    onChange: (value: string[]) => void;
    placeholder?: string;
    label?: string;
    /** Also offer the typed text as a new value. */
    create?: boolean;
    search?: Search;
    /** Labels for values the options may not hold, such as a search's current value. */
    selected?: Option[];
}) {
    const labelOf = (v: string) => [...options, ...selected].find((o) => o.value === v)?.label ?? v;
    return (
        <Combobox
            multiple
            value={value}
            onValueChange={(v) => onChange((v as string[]) ?? [])}
            itemToLabel={labelOf}
            {...searching(search)}
        >
            <ComboboxChips className="flex min-h-control flex-wrap items-center gap-1 border border-line-strong bg-bg px-1 py-0.5 focus-within:outline-2 focus-within:outline-solid focus-within:-outline-offset-2 focus-within:outline-ring">
                <ComboboxValue>
                    {(state) =>
                        (state.value as string[]).map((v, i) => (
                            <ComboboxChip
                                key={v}
                                value={v}
                                className="flex items-center gap-1 border border-line bg-soft px-1.5"
                            >
                                {state.labels[i]}
                                <ComboboxChipRemove
                                    aria-label={`Remove ${state.labels[i]}`}
                                    className={`cursor-pointer text-mute hover:text-fg ${focusRing}`}
                                >
                                    <X size={12} aria-hidden="true" />
                                </ComboboxChipRemove>
                            </ComboboxChip>
                        ))
                    }
                </ComboboxValue>
                <ComboboxInput
                    aria-label={label}
                    placeholder={placeholder}
                    className="h-6 min-w-16 flex-1 bg-transparent px-1 outline-none placeholder:text-mute"
                />
            </ComboboxChips>
            <List
                options={options}
                search={search}
                onCreate={create ? (q) => q && !value.includes(q) && onChange([...value, q]) : undefined}
            />
        </Combobox>
    );
}

/**
 * A button that opens a list to pick several from, with a search at its top,
 * such as a filter. The button shows `text`; below `md` on a touch screen the
 * list is a sheet.
 */
export function PickerButton({
    text,
    icon,
    label,
    options,
    value,
    onChange,
    search,
    defaultOpen = false,
}: {
    text: ReactNode;
    icon?: IconSource;
    label: string;
    options: Option[];
    value: string[];
    onChange: (value: string[]) => void;
    search?: Search;
    /** Opens as it mounts. */
    defaultOpen?: boolean;
}) {
    const [button, setButton] = useState<HTMLButtonElement | null>(null);
    const [query, setQuery] = useState('');
    const [open, setOpen] = useState(false);
    const toggle = (next: boolean) => {
        setOpen(next);
        if (!next) return;
        setQuery('');
        if (search?.query === '') search.reload();
        else search?.setQuery('');
    };
    useEffect(() => {
        if (defaultOpen) toggle(true);
    }, []);
    const labelOf = (v: string) => options.find((o) => o.value === v)?.label ?? v;
    const lead = options.some((o) => o.icon);
    return (
        <Combobox
            multiple
            presentation="auto"
            open={open}
            value={value}
            onValueChange={(v) => onChange((v as string[]) ?? [])}
            itemToLabel={labelOf}
            query={query}
            filter={search ? false : undefined}
            status={search?.status}
            onQueryChange={(q, details) => {
                setQuery(q);
                // Choosing one empties the input, so the list starts over too.
                if (open) search?.setQuery(q, { composing: details.composing });
            }}
            onOpenChange={toggle}
            onOpenChangeComplete={(open) => !open && button?.focus()}
        >
            <ComboboxTrigger ref={setButton} className={`${buttonClass()} flex-none`}>
                <Icon icon={icon} className="text-mute" />
                <span className="max-w-72 truncate">{text}</span>
                <ChevronDown size={14} aria-hidden="true" className="text-mute" />
            </ComboboxTrigger>
            <ComboboxContent
                anchor={button}
                collisionPadding={16}
                className={`${popup} ${fade} flex max-h-(--available-height) w-64 flex-col p-0 data-[presentation=sheet]:w-full data-[presentation=sheet]:max-w-none`}
            >
                <div className="flex h-control flex-none items-center gap-2 border-b border-line px-2">
                    <SearchIcon size={14} aria-hidden="true" className="flex-none text-mute" />
                    <ComboboxInput
                        autoFocus
                        aria-label={`Search ${label}`}
                        placeholder="Search…"
                        className="h-full min-w-0 flex-1 bg-transparent outline-none placeholder:text-mute"
                    />
                    {value.length > 0 && <ComboboxClear className={clearClass}>Clear</ComboboxClear>}
                </div>
                <ComboboxEmpty className="px-2 py-1.5 text-mute">
                    {search?.status === 'loading' ? 'Searching…' : 'Nothing matches.'}
                </ComboboxEmpty>
                <ComboboxList className="min-h-0 overflow-auto p-1">
                    {options.map((o) => (
                        <Item key={o.value} o={o} lead={lead} />
                    ))}
                </ComboboxList>
            </ComboboxContent>
        </Combobox>
    );
}
