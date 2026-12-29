import { useForm } from '@inertiajs/react';
import { Button } from '@/components/ui/button';
import { Modal } from '@/components/ui/dialog';
import { Field, TextInput } from '@/components/ui/field';

/** Creates something from a name or two: a workspace, a project. */
export function NameDialog({
    open,
    onClose,
    title,
    action,
    fields,
    note,
}: {
    open: boolean;
    onClose: () => void;
    title: string;
    action: string;
    fields: [string, string][];
    note?: string;
}) {
    const form = useForm<Record<string, string>>({});
    const submit = (e: React.FormEvent) => {
        e.preventDefault();
        if (form.processing) return;
        form.post(action, {
            onSuccess: () => {
                form.reset();
                onClose();
            },
        });
    };
    return (
        <Modal open={open} onOpenChange={(o) => !o && onClose()} title={title}>
            <form onSubmit={submit} className="flex flex-col gap-3">
                {fields.map(([name, label], i) => (
                    <Field key={name} label={label} error={form.errors[name]}>
                        <TextInput
                            data-autofocus={i === 0 || undefined}
                            value={form.data[name] ?? ''}
                            onChange={(e) => form.setData(name, e.target.value)}
                        />
                    </Field>
                ))}
                {note && <p className="text-mute">{note}</p>}
                <div className="flex justify-end">
                    <Button type="submit" variant="primary" disabled={form.processing}>
                        Create
                    </Button>
                </div>
            </form>
        </Modal>
    );
}

export function NewWorkspaceDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
    return (
        <NameDialog
            open={open}
            onClose={onClose}
            title="New Workspace"
            action="/workspaces"
            fields={[['name', 'Name']]}
        />
    );
}

export function NewProjectDialog({
    open,
    onClose,
    workspace,
}: {
    open: boolean;
    onClose: () => void;
    workspace: string;
}) {
    return (
        <NameDialog
            open={open}
            onClose={onClose}
            title="New Project"
            action={`/w/${workspace}/projects`}
            fields={[
                ['name', 'Name'],
                ['key', 'Key, 2–10 letters'],
            ]}
            note="Starts with a simple config you can edit."
        />
    );
}
