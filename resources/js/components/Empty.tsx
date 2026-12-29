import type { ReactNode } from 'react';

/** A page or view with nothing in it: what's missing, and the button for the next step. */
export function Empty({ children, action }: { children: ReactNode; action?: ReactNode }) {
    return (
        <div className="flex flex-col items-center gap-4 px-4 py-16 text-center text-mute">
            <p>{children}</p>
            {action}
        </div>
    );
}
