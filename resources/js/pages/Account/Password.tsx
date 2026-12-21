import { useForm } from '@inertiajs/react';
import { PageBody } from '@/components/PageBody';
import { accountSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { toast } from '@/components/ui/toast';
import { AppShell } from '@/layouts/AppShell';

export default function Password({ hasPassword }: { hasPassword: boolean }) {
    const form = useForm({ current_password: '', password: '', password_confirmation: '' });
    return (
        <AppShell section={accountSection}>
            <PageBody>
                <form
                    className="flex md:max-w-sm flex-col gap-3"
                    onSubmit={(e) => {
                        e.preventDefault();
                        if (form.processing) return;
                        form.put('/account/password', {
                            onSuccess: () =>
                                toast.success(hasPassword ? 'Password changed' : 'Password set', {
                                    description: 'Your other devices are signed out.',
                                }),
                            onFinish: () => form.reset(),
                        });
                    }}
                >
                    {!hasPassword && <p className="text-mute">No password yet. This account signs in with SSO.</p>}
                    {hasPassword && (
                        <Field label="Current password" error={form.errors.current_password}>
                            <TextInput
                                type="password"
                                autoComplete="current-password"
                                value={form.data.current_password}
                                onChange={(e) => form.setData('current_password', e.target.value)}
                            />
                        </Field>
                    )}
                    <Field label="New password" hint="At least 8 characters." error={form.errors.password}>
                        <TextInput
                            type="password"
                            autoComplete="new-password"
                            value={form.data.password}
                            onChange={(e) => form.setData('password', e.target.value)}
                        />
                    </Field>
                    <Field label="Confirm password" error={form.errors.password_confirmation}>
                        <TextInput
                            type="password"
                            autoComplete="new-password"
                            value={form.data.password_confirmation}
                            onChange={(e) => form.setData('password_confirmation', e.target.value)}
                        />
                    </Field>
                    <Button type="submit" variant="primary" disabled={form.processing} className="self-start">
                        {hasPassword ? 'Change Password' : 'Set Password'}
                    </Button>
                </form>
            </PageBody>
        </AppShell>
    );
}
