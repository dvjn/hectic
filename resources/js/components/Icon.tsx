import { usePage } from '@inertiajs/react';
import { Icon as Drawn, type LucideIcon, type LucideIconNode } from 'lucide-react';
import type { ReactNode } from 'react';

/** One of the app's icons, or one the project's config uses: 'bug', 'bug:red', or ':red' for a dot. */
export type IconSource = LucideIcon | string;

const dot: LucideIconNode[] = [['circle', { cx: 12, cy: 12, r: 5, fill: 'currentColor', stroke: 'none' }]];

/**
 * An icon next to a name, or nothing for ''. The page's `icons` hold the shapes
 * of those the config names, and `app.css` the colors, which amber text overrides.
 */
export function Icon({ icon, className = '' }: { icon?: IconSource; className?: string }) {
    const { icons } = usePage<{ icons?: Record<string, LucideIconNode[]> }>().props;
    const look = { size: 14, className: `flex-none ${className}`, 'aria-hidden': true };
    if (icon && typeof icon !== 'string') {
        const Glyph = icon;
        return <Glyph {...look} />;
    }
    const [name, color] = (icon ?? '').split(':');
    const shapes = name ? icons?.[name] : color && dot;
    return shapes ? (
        <Drawn {...look} data-color={color} iconNode={shapes.map(([tag, attrs], key) => [tag, { ...attrs, key }])} />
    ) : null;
}

/** A name in running text, with its icon if it has one. */
export function Named({ icon, children }: { icon?: IconSource; children: ReactNode }) {
    return (
        <>
            <Icon icon={icon} className="mr-1 inline text-mute" />
            {children}
        </>
    );
}

/** A row's icon, or its empty place. A list leaves the column out when none of its rows has one. */
export function IconColumn({ icon, className = 'text-mute' }: { icon?: IconSource; className?: string }) {
    return (
        <span aria-hidden="true" className={`flex h-5 w-3.5 flex-none items-center ${className}`}>
            <Icon icon={icon} />
        </span>
    );
}
