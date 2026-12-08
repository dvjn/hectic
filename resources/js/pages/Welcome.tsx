import { useForm } from '@inertiajs/react';
import { Button } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';

interface Props {
    oidcEnabled: boolean;
    signedInAs: string | null;
}

export default function Welcome({ oidcEnabled, signedInAs }: Props) {
    const form = useForm({ name: '' });
    return (
        <main className="flex min-h-screen flex-col items-center justify-center gap-4 p-6">
            <h1 className="text-lg font-bold">Hectic</h1>
            {signedInAs ? (
                <form
                    className="flex w-80 flex-col gap-3"
                    onSubmit={(e) => {
                        e.preventDefault();
                        if (!form.processing) form.post('/workspaces');
                    }}
                >
                    <p className="text-mute">Signed in as {signedInAs}. Create a workspace to start.</p>
                    <Field label="Workspace name" error={form.errors.name}>
                        <TextInput value={form.data.name} onChange={(e) => form.setData('name', e.target.value)} />
                    </Field>
                    <Button type="submit" variant="primary" hint="↵" disabled={form.processing}>
                        Create Workspace
                    </Button>
                </form>
            ) : (
                oidcEnabled && (
                    <a
                        href="/auth/oidc"
                        className="border border-accent bg-accent px-3 py-1.5 font-semibold text-on-accent"
                    >
                        Sign in
                    </a>
                )
            )}
        </main>
    );
}
