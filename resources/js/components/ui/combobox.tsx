import { Check, Plus, X } from 'lucide-react';
import {
    Combobox,
    ComboboxChip,
    ComboboxChipRemove,
    ComboboxChips,
    ComboboxContent,
    ComboboxCreate,
    ComboboxEmpty,
    ComboboxGroup,
    ComboboxGroupLabel,
    ComboboxInput,
    ComboboxItem,
    ComboboxItemIndicator,
    ComboboxList,
    ComboboxValue,
} from '@ui-sdk/react/combobox';
import type { Option } from './select';
import { control, fade, focusRing, item, popup } from './styles';

function Item({ o }: { o: Option }) {
    return (
        <ComboboxItem value={o.value} label={o.label} className={item}>
            <span className="flex-1 truncate">{o.label}</span>
            <ComboboxItemIndicator className="text-accent-text">
                <Check size={14} aria-hidden="true" />
            </ComboboxItemIndicator>
        </ComboboxItem>
    );
}

function List({ options, onCreate }: { options: Option[]; onCreate?: (query: string) => void }) {
    const groups: { label: string; options: Option[] }[] = [];
    for (const o of options) {
        const last = groups.at(-1);
        if (o.group && last?.label === o.group) last.options.push(o);
        else if (o.group) groups.push({ label: o.group, options: [o] });
    }
    return (
        <ComboboxContent className={`${popup} ${fade} max-h-(--available-height) min-w-(--anchor-width) overflow-auto`}>
            {!onCreate && <ComboboxEmpty className="px-2 py-1.5 text-mute">Nothing matches.</ComboboxEmpty>}
            <ComboboxList>
                {groups.map((g) => (
                    <ComboboxGroup key={g.label}>
                        <ComboboxGroupLabel className="px-2 pt-2 pb-1 text-meta text-mute">
                            {g.label}
                        </ComboboxGroupLabel>
                        {g.options.map((o) => (
                            <Item key={o.value} o={o} />
                        ))}
                    </ComboboxGroup>
                ))}
                {options
                    .filter((o) => !o.group)
                    .map((o) => (
                        <Item key={o.value} o={o} />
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

/** Search a long list and pick one, such as a person or a work item. */
export function Picker({
    options,
    value,
    onChange,
    placeholder = 'Search…',
    label,
}: {
    options: Option[];
    value: string | null;
    onChange: (value: string | null) => void;
    placeholder?: string;
    label?: string;
}) {
    const labelOf = (v: string) => options.find((o) => o.value === v)?.label ?? v;
    return (
        <Combobox value={value} onValueChange={(v) => onChange((v as string | null) ?? null)} itemToLabel={labelOf}>
            <ComboboxInput aria-label={label} placeholder={placeholder} className={control} />
            <List options={options} />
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
}: {
    options: Option[];
    value: string[];
    onChange: (value: string[]) => void;
    placeholder?: string;
    label?: string;
    /** Also offer the typed text as a new value. */
    create?: boolean;
}) {
    const labelOf = (v: string) => options.find((o) => o.value === v)?.label ?? v;
    return (
        <Combobox multiple value={value} onValueChange={(v) => onChange((v as string[]) ?? [])} itemToLabel={labelOf}>
            <ComboboxChips className="flex min-h-control flex-wrap items-center gap-1 border border-line bg-bg px-1 py-0.5 focus-within:outline-2 focus-within:outline-solid focus-within:-outline-offset-2 focus-within:outline-accent">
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
                onCreate={create ? (q) => q && !value.includes(q) && onChange([...value, q]) : undefined}
            />
        </Combobox>
    );
}
