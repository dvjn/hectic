import { Check, ChevronDown } from 'lucide-react';
import {
    Select as BaseSelect,
    SelectContent,
    SelectItem,
    SelectItemIndicator,
    SelectTrigger,
    SelectValue,
} from '@ui-sdk/react/select';
import { Icon, IconColumn } from '@/components/Icon';
import { control, fade, item, popup } from './styles';

export interface Option {
    value: string;
    label: string;
    /** The name of an icon the config gives it. */
    icon?: string;
    // Options with a group are listed under its name, in the order given.
    group?: string;
}

/** One value from a short list. An empty value means none. */
export function Select({
    options,
    value,
    onChange,
    placeholder = '—',
    clearable = false,
    label,
    className = '',
}: {
    options: Option[];
    value: string | null;
    onChange: (value: string | null) => void;
    placeholder?: string;
    clearable?: boolean;
    label?: string;
    className?: string;
}) {
    const items = clearable ? [{ value: '', label: placeholder }, ...options] : options;
    const lead = items.some((o) => o.icon);
    return (
        <BaseSelect
            items={items}
            value={value ?? (clearable ? '' : null)}
            onValueChange={(v) => onChange(v === '' || v === null ? null : (v as string))}
            placeholder={placeholder}
        >
            <SelectTrigger
                aria-label={label}
                className={`${control} flex cursor-pointer items-center justify-between gap-2 text-left data-open:border-accent data-placeholder:text-mute ${className}`}
            >
                <span className="flex min-w-0 items-center gap-2">
                    <Icon icon={options.find((o) => o.value === value)?.icon} className="text-mute" />
                    <SelectValue className="truncate" />
                </span>
                <ChevronDown size={14} aria-hidden="true" className="flex-none text-mute" />
            </SelectTrigger>
            <SelectContent
                collisionPadding={16}
                className={`${popup} ${fade} max-h-(--available-height) min-w-(--anchor-width) overflow-auto`}
            >
                {items.map((o) => (
                    <SelectItem key={o.value} value={o.value} className={item}>
                        {lead && <IconColumn icon={o.icon} />}
                        <span className="flex-1 truncate">{o.label}</span>
                        <SelectItemIndicator className="text-accent-text">
                            <Check size={14} aria-hidden="true" />
                        </SelectItemIndicator>
                    </SelectItem>
                ))}
            </SelectContent>
        </BaseSelect>
    );
}
