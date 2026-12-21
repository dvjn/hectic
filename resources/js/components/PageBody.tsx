import type { ReactNode } from 'react';

/** The body of a settings page: its sections in one column. */
export function PageBody({ children }: { children: ReactNode }) {
    return <div className="flex max-w-3xl min-w-0 flex-col gap-8 p-4">{children}</div>;
}

export function PageSection({ title, lead, children }: { title?: string; lead?: ReactNode; children: ReactNode }) {
    return (
        <section className="flex min-w-0 flex-col gap-3">
            {title && <h2 className="font-semibold">{title}</h2>}
            {lead && <p className="text-mute">{lead}</p>}
            {children}
        </section>
    );
}
