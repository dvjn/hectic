import { useForm } from '@inertiajs/react';
import { PageBody } from '@/components/PageBody';
import { accountSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { toast } from '@/components/ui/toast';
import { AppShell } from '@/layouts/AppShell';

interface Props {
    account: { name: string; handle: string; email: string };
}

export default function Profile({ account }: Props) {
    const form = useForm({ name: account.name, handle: account.handle });
    return (
        <AppShell section={accountSection}>
            <PageBody>
                <form
                    className="flex md:max-w-sm flex-col gap-3"
                    onSubmit={(e) => {
                        e.preventDefault();
                        if (form.processing) return;
                        form.patch('/account', {
                            onSuccess: () => {
                                form.setDefaults();
                                toast.success('Profile saved');
                            },
                        });
                    }}
                >
                    <Field label="Email">
                        <TextInput value={account.email} readOnly />
                    </Field>
                    <Field label="Name" error={form.errors.name}>
                        <TextInput
                            autoComplete="name"
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                        />
                    </Field>
                    <Field label="Handle" error={form.errors.handle}>
                        <TextInput
                            value={form.data.handle}
                            onChange={(e) => form.setData('handle', e.target.value.toLowerCase())}
                        />
                    </Field>
                    <Button
                        type="submit"
                        variant="primary"
                        disabled={form.processing || !form.isDirty}
                        className="self-start"
                    >
                        Save
                    </Button>
                </form>
            </PageBody>
        </AppShell>
    );
}
