import { AppShell } from '@/layouts/AppShell';
import type { Shell } from '@/types';

export default function Show(shell: Shell) {
    return (
        <AppShell shell={shell} title={shell.workspace.name}>
            <div className="flex h-full items-center justify-center text-mute">
                No projects yet. Create one with New Project in the sidebar.
            </div>
        </AppShell>
    );
}
