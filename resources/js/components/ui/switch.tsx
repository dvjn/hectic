import { Switch as BaseSwitch, SwitchThumb } from '@ui-sdk/react/switch';
import type { ReactNode } from 'react';
import { buttonRing } from './styles';

/** A setting that takes effect as soon as it's turned on or off. */
export function Switch({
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
            <BaseSwitch
                checked={checked}
                disabled={disabled}
                onCheckedChange={(next) => onChange(next)}
                className={`mt-0.5 flex h-4 w-7 flex-none cursor-pointer items-center border border-line-strong bg-bg px-0.5 data-checked:border-accent data-checked:bg-accent data-disabled:cursor-not-allowed data-disabled:opacity-50 ${buttonRing}`}
            >
                <SwitchThumb className="size-2.5 bg-mute transition-transform motion-reduce:transition-none data-checked:translate-x-3 data-checked:bg-on-accent rtl:data-checked:-translate-x-3" />
            </BaseSwitch>
            <span className="flex flex-col">
                {label}
                {hint && <span className="text-meta text-mute">{hint}</span>}
            </span>
        </label>
    );
}
