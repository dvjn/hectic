import type { ReactNode } from 'react';
import { Toaster } from '@/components/ui/toast';

/** The frame of the pages before the app: signing in, the first account, the first workspace. */
export function CentredShell({ title, lead, children }: { title: string; lead?: ReactNode; children: ReactNode }) {
    return (
        <main className="flex min-h-screen flex-col items-center justify-center p-4">
            <div className="flex w-full max-w-80 flex-col gap-4">
                <span className="font-bold">Hectic</span>
                <div className="flex flex-col gap-1">
                    <h1 className="text-lg font-semibold">{title}</h1>
                    {lead && <p className="text-mute">{lead}</p>}
                </div>
                {children}
            </div>
            <Toaster />
        </main>
    );
}
