import { Button as BaseButton } from '@ui-sdk/react/button';
import type { ComponentProps, ReactNode } from 'react';
import { buttonRing } from './styles';

type Variant = 'primary' | 'secondary' | 'ghost' | 'danger';

const looks: Record<Variant, string> = {
    primary:
        'border-accent bg-accent font-semibold text-on-accent hover:brightness-110 data-disabled:border-line data-disabled:bg-line data-disabled:text-mute data-disabled:hover:brightness-100',
    secondary: 'border-line-strong bg-bg text-fg hover:bg-soft data-disabled:opacity-50',
    ghost: 'border-transparent bg-transparent text-mute hover:bg-soft hover:text-fg data-disabled:opacity-50',
    danger: 'border-line-strong bg-bg text-danger hover:bg-soft data-disabled:opacity-50',
};

export const buttonClass = (variant: Variant = 'secondary') =>
    `inline-flex h-control cursor-pointer items-center gap-2 border px-3 whitespace-nowrap ${buttonRing} data-disabled:cursor-default data-pending:cursor-wait ${looks[variant]}`;

type ButtonProps = Omit<ComponentProps<typeof BaseButton>, 'className'> & {
    variant?: Variant;
    hint?: string;
    className?: string;
};

export function Button({ variant = 'secondary', hint, className = '', children, ...rest }: ButtonProps) {
    return (
        <BaseButton className={`${buttonClass(variant)} ${className}`} {...rest}>
            <span className="inline-flex items-center gap-1.5">{children as ReactNode}</span>
            {hint && (
                <span className="inline-flex max-md:hidden">
                    <Kbd onAccent={variant === 'primary'}>{hint}</Kbd>
                </span>
            )}
        </BaseButton>
    );
}

type IconButtonProps = Omit<ComponentProps<typeof BaseButton>, 'className' | 'aria-label'> & {
    label: string;
    active?: boolean;
    className?: string;
};

export function IconButton({ label, active = false, className = '', children, ...rest }: IconButtonProps) {
    return (
        <BaseButton
            aria-label={label}
            className={`inline-flex h-6 w-6 flex-none cursor-pointer items-center justify-center border ${buttonRing} ${active ? 'border-accent bg-accent-soft text-fg' : 'border-transparent text-mute hover:bg-soft hover:text-fg'} ${className}`}
            {...rest}
        >
            {children as ReactNode}
        </BaseButton>
    );
}

export function Kbd({ children, onAccent = false }: { children: ReactNode; onAccent?: boolean }) {
    return (
        <kbd
            className={`inline-flex h-5 min-w-5 items-center justify-center px-1 text-meta font-normal ${onAccent ? 'bg-on-accent/15 text-on-accent' : 'bg-line-strong text-fg'}`}
        >
            {children}
        </kbd>
    );
}
