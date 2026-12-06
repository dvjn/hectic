import { router } from '@inertiajs/react';
import { useState } from 'react';
import { Button } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';

interface Props {
    oidcEnabled: boolean;
    signedInAs: string | null;
}

export default function Welcome({ oidcEnabled, signedInAs }: Props) {
    const [name, setName] = useState('');
    const [errors, setErrors] = useState<Record<string, string>>({});
    return (
        <main className="flex min-h-screen flex-col items-center justify-center gap-4 p-6">
            <h1 className="flex items-center gap-2 text-lg font-bold">
                <span className="bg-accent px-1.5 text-on-accent">H</span> Hectic
            </h1>
            {signedInAs ? (
                <form
                    className="flex w-80 flex-col gap-3"
                    onSubmit={(e) => {
                        e.preventDefault();
                        router.post('/workspaces', { name }, { onError: setErrors });
                    }}
                >
                    <p className="text-mute">Signed in as {signedInAs}. Create a workspace to start.</p>
                    <Field label="Workspace name" error={errors.name}>
                        <TextInput value={name} onChange={(e) => setName(e.target.value)} />
                    </Field>
                    <Button type="submit" variant="primary" hint="↵">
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
