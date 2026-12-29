import { Head } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { Toaster } from '@/components/ui/toast';

// Below `md` a form is the whole screen: full width, with fields and buttons a thumb can hit, and text a phone doesn't zoom into.
const phone =
    'max-md:text-body max-md:[--spacing-control:3rem] max-md:[--text-body--line-height:1.5rem] max-md:[--text-body:1rem] max-md:[--text-meta--line-height:1.25rem] max-md:[--text-meta:0.8125rem] max-md:[&_a]:justify-center max-md:[&_button]:justify-center';

/**
 * The frame of the pages before the app: signing in, the first account, the
 * first workspace. Below `md`, a header like the app's over the form.
 */
export function CentredShell({ title, lead, children }: { title: string; lead?: ReactNode; children: ReactNode }) {
    return (
        // Phone browsers' bars and keyboard change the height there is, so below `md` it's as tall as what's in it.
        <main className={`flex flex-col md:min-h-dvh md:items-center md:justify-center md:p-4 ${phone}`}>
            <Head title={`${title} · Hectic`} />
            <div className="chrome flex h-bar flex-none items-center border-b border-line px-4 font-semibold md:hidden">
                Hectic
            </div>
            <div className="flex w-full flex-col gap-4 max-md:gap-6 max-md:px-4 max-md:py-8 md:max-w-80">
                <span className="font-bold max-md:hidden">Hectic</span>
                <div className="flex flex-col gap-1">
                    <h1 className="text-lg font-semibold max-md:text-2xl">{title}</h1>
                    {lead && <p className="text-mute">{lead}</p>}
                </div>
                {children}
            </div>
            <Toaster />
        </main>
    );
}
