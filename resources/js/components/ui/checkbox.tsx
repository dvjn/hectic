import { Checkbox as BaseCheckbox, CheckboxIndicator } from '@ui-sdk/react/checkbox';
import { Check } from 'lucide-react';
import type { ReactNode } from 'react';
import { buttonRing } from './styles';

/** A setting that's on or off, with what it does under its name. */
export function Checkbox({
    label,
    hint,
    checked,
    disabled = false,
    onChange,
}: {
    label: string;
    hint?: ReactNode;
    checked: boolean;
    disabled?: boolean;
    onChange: (checked: boolean) => void;
}) {
    return (
        <label className={`flex items-start gap-2 ${disabled ? 'cursor-not-allowed' : 'cursor-pointer'}`}>
            <BaseCheckbox
                checked={checked}
                disabled={disabled}
                onCheckedChange={(next) => onChange(next === true)}
                className={`mt-0.5 flex h-4 w-4 flex-none cursor-pointer items-center data-disabled:cursor-not-allowed data-disabled:opacity-50 justify-center border border-line-strong bg-bg data-checked:border-accent data-checked:bg-accent data-checked:text-on-accent ${buttonRing}`}
            >
                <CheckboxIndicator>
                    <Check size={12} aria-hidden="true" />
                </CheckboxIndicator>
            </BaseCheckbox>
            <span className="flex flex-col">
                {label}
                {hint && <span className="text-meta text-mute">{hint}</span>}
            </span>
        </label>
    );
}
