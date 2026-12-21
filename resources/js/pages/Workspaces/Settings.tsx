import { useForm } from '@inertiajs/react';
import { Trash } from 'lucide-react';
import { useState } from 'react';
import { PageBody, PageSection } from '@/components/PageBody';
import { workspaceSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { toast } from '@/components/ui/toast';
import { AppShell } from '@/layouts/AppShell';
import type { Shell } from '@/types';

export default function Settings({ workspace }: Shell) {
    const base = `/w/${workspace.slug}`;
    return (
        <AppShell section={workspaceSection(workspace.slug)}>
            <PageBody>
                <Rename base={base} name={workspace.name} />
                <Delete base={base} name={workspace.name} />
            </PageBody>
        </AppShell>
    );
}

function Rename({ base, name }: { base: string; name: string }) {
    const form = useForm({ name });
    return (
        <form
            className="flex flex-wrap items-end gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (form.processing) return;
                form.patch(base, {
                    preserveScroll: true,
                    onSuccess: () => {
                        form.setDefaults();
                        toast.success('Workspace renamed');
                    },
                });
            }}
        >
            <div className="w-full md:w-64">
                <Field label="Name" error={form.errors.name}>
                    <TextInput value={form.data.name} onChange={(e) => form.setData('name', e.target.value)} />
                </Field>
            </div>
            <Button type="submit" disabled={form.processing || !form.isDirty}>
                Rename
            </Button>
        </form>
    );
}

function Delete({ base, name }: { base: string; name: string }) {
    const [sure, setSure] = useState(false);
    const form = useForm({ name: '' });
    const cancel = () => {
        setSure(false);
        form.reset();
        form.clearErrors();
    };
    return (
        <PageSection
            title="Delete Workspace"
            lead={`Deletes ${name} with its projects and work items. This can't be undone.`}
        >
            {sure ? (
                <form
                    className="flex flex-wrap items-start gap-3"
                    onSubmit={(e) => {
                        e.preventDefault();
                        if (!form.processing && form.data.name === name) form.delete(base);
                    }}
                >
                    <div className="w-full md:w-64">
                        <Field label="Type the workspace's name" error={form.errors.name}>
                            <TextInput
                                autoFocus
                                autoComplete="off"
                                value={form.data.name}
                                onChange={(e) => form.setData('name', e.target.value)}
                            />
                        </Field>
                    </div>
                    <Button
                        type="submit"
                        variant="danger"
                        disabled={form.processing || form.data.name !== name}
                        className="md:mt-6"
                    >
                        <Trash size={14} aria-hidden="true" />
                        Delete {name}
                    </Button>
                    <Button variant="ghost" onClick={cancel} className="md:mt-6">
                        Cancel
                    </Button>
                </form>
            ) : (
                <div className="flex gap-2">
                    <Button variant="danger" onClick={() => setSure(true)}>
                        <Trash size={14} aria-hidden="true" />
                        Delete Workspace
                    </Button>
                </div>
            )}
        </PageSection>
    );
}
