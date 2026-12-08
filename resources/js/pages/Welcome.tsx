import { router, useForm } from '@inertiajs/react';
import { Button } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { CentredShell } from '@/layouts/CentredShell';

export default function Welcome({ signedInAs }: { signedInAs: string }) {
    const form = useForm({ name: '' });
    return (
        <CentredShell
            title="Create Workspace"
            lead="You aren't in a workspace yet. Create one, or ask an admin of one to add you."
        >
            <form
                className="flex flex-col gap-3"
                onSubmit={(e) => {
                    e.preventDefault();
                    if (!form.processing) form.post('/workspaces');
                }}
            >
                <Field label="Name" error={form.errors.name}>
                    <TextInput
                        autoFocus
                        value={form.data.name}
                        onChange={(e) => form.setData('name', e.target.value)}
                    />
                </Field>
                <Button type="submit" variant="primary" disabled={form.processing}>
                    Create Workspace
                </Button>
            </form>
            <div className="flex items-center justify-between gap-2 border-t border-line pt-3">
                <span className="min-w-0 truncate text-mute">{signedInAs}</span>
                <span className="flex gap-1">
                    <Button variant="ghost" onClick={() => router.visit('/account')}>
                        Account
                    </Button>
                    <Button variant="ghost" onClick={() => router.post('/logout')}>
                        Sign Out
                    </Button>
                </span>
            </div>
        </CentredShell>
    );
}
