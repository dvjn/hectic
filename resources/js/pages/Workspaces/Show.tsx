import { useState } from 'react';
import { Empty } from '@/components/Empty';
import { NewProjectDialog } from '@/components/shell/NameDialog';
import { Button } from '@/components/ui/button';
import { AppShell } from '@/layouts/AppShell';
import type { Shell } from '@/types';

/** A workspace with no projects; one with some opens its first. */
export default function Show({ workspace }: Shell) {
    const [creating, setCreating] = useState(false);
    return (
        <AppShell title={workspace.name}>
            <Empty
                action={
                    <Button variant="primary" onClick={() => setCreating(true)}>
                        New Project
                    </Button>
                }
            >
                No projects yet.
            </Empty>
            <NewProjectDialog open={creating} onClose={() => setCreating(false)} workspace={workspace.slug} />
        </AppShell>
    );
}
