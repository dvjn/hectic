import { DateInput } from '@ui-sdk/react/date-input';
import { NumberInput, NumberInputControl } from '@ui-sdk/react/number-input';
import { control } from './styles';

export function NumberField({
    value,
    onChange,
    min,
    max,
    integer = false,
    label,
}: {
    value: number | null;
    onChange: (value: number | null) => void;
    min?: number;
    max?: number;
    integer?: boolean;
    label?: string;
}) {
    return (
        <NumberInput
            value={value}
            onValueChange={(v) => onChange(v)}
            min={min}
            max={max}
            step={integer ? 1 : undefined}
        >
            <NumberInputControl aria-label={label} className={control} />
        </NumberInput>
    );
}

export function DateField({
    value,
    onChange,
    label,
}: {
    value: string | null;
    onChange: (value: string | null) => void;
    label?: string;
}) {
    return (
        <DateInput
            aria-label={label}
            value={value}
            onValueChange={(v) => onChange(v)}
            className={`${control} flex items-center gap-0.5 focus-within:outline-2 focus-within:outline-solid focus-within:-outline-offset-2 focus-within:outline-accent [&_[data-slot=date-input-segment]]:[field-sizing:content] [&_[data-slot=date-input-segment]]:bg-transparent [&_[data-slot=date-input-segment]]:outline-none [&_[data-slot=date-input-segment][data-placeholder]]:text-mute [&_[data-slot=date-input-segment]:focus]:bg-accent-soft`}
        />
    );
}
