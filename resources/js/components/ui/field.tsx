import { Field as BaseField, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field';
import { Input } from '@ui-sdk/react/input';
import { Textarea } from '@ui-sdk/react/textarea';
import type { ComponentProps, ReactNode } from 'react';
import { box, control } from './styles';

/** A label above its control, with a hint and a server error below. */
export function Field({
    label,
    hint,
    error,
    children,
}: {
    label: ReactNode;
    hint?: ReactNode;
    error?: string;
    children: ReactNode;
}) {
    return (
        <BaseField invalid={error ? true : undefined} className="flex flex-col gap-1">
            <FieldLabel className="text-mute">{label}</FieldLabel>
            {children}
            {hint && <FieldDescription className="text-meta text-mute">{hint}</FieldDescription>}
            {error && (
                <FieldError className="text-danger" match>
                    {error}
                </FieldError>
            )}
        </BaseField>
    );
}

export function TextInput({
    className = '',
    ...rest
}: Omit<ComponentProps<typeof Input>, 'className'> & { className?: string }) {
    return <Input className={`${control} ${className}`} {...rest} />;
}

export function TextArea({
    className = '',
    ...rest
}: Omit<ComponentProps<typeof Textarea>, 'className'> & { className?: string }) {
    return <Textarea className={`${box} min-h-24 py-1.5 ${className}`} {...rest} />;
}
