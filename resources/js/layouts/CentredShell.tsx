import type { ReactNode } from 'react';
import { Toaster } from '@/components/ui/toast';

/** The frame of the pages before the app: signing in, the first account, the first workspace. */
export function CentredShell({ title, lead, children }: { title: string; lead?: ReactNode; children: ReactNode }) {
    return (
        // Phone browsers' bars and keyboard change the height there is, so below `md` it's as tall as what's in it.
        <main className="flex flex-col items-center px-4 py-16 md:min-h-dvh md:justify-center md:py-4">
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
