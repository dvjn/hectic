import { Field as BaseField, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field';
import { Input } from '@ui-sdk/react/input';
import { Textarea } from '@ui-sdk/react/textarea';
import type { ComponentProps, ReactNode } from 'react';
import { IconColumn, type IconSource } from '@/components/Icon';
import { box, control } from './styles';

/**
 * A label above its control, or beside it in a `row`, with a hint and a server
 * error below. In a `row`, an `icon` of '' keeps the place of one, in a column
 * of fields where others have theirs.
 */
export function Field({
    label,
    icon,
    hint,
    error,
    row = false,
    children,
}: {
    label: ReactNode;
    icon?: IconSource;
    hint?: ReactNode;
    error?: string;
    row?: boolean;
    children: ReactNode;
}) {
    const body = (
        <>
            {children}
            {hint && <FieldDescription className="text-meta text-mute">{hint}</FieldDescription>}
            {error && (
                <FieldError className="text-danger" match>
                    {error}
                </FieldError>
            )}
        </>
    );
    return (
        <BaseField invalid={error ? true : undefined} className={row ? 'flex gap-4' : 'flex flex-col gap-1'}>
            <FieldLabel className={`flex gap-2 text-mute ${row ? 'flex-none py-1.5' : ''}`}>
                {(row ? icon !== undefined : icon) && <IconColumn icon={icon} />}
                <span className={row ? 'w-24 wrap-break-word' : ''}>{label}</span>
            </FieldLabel>
            {row ? <div className="flex min-w-0 flex-1 flex-col gap-1">{body}</div> : body}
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
