import { useForm } from '@inertiajs/react';
import { TriangleAlert } from 'lucide-react';
import { PageBody, PageSection } from '@/components/PageBody';
import { ReadOnly } from '@/components/ReadOnly';
import { adminSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Switch } from '@/components/ui/switch';
import { AppShell } from '@/layouts/AppShell';

interface Props {
    passwords: {
        enabled: boolean;
        /** The environment variable that sets it, if one does. */
        locked: string;
    };
    /** The mailer that sends sign-in codes: `log` sends none. */
    mailer: string;
}

export default function SignIn({ passwords, mailer }: Props) {
    const form = useForm({ enabled: passwords.enabled });
    const locked = passwords.locked !== '';
    return (
        <AppShell section={adminSection} actions={locked && <ReadOnly why="Set by the environment" />}>
            <PageBody>
                <PageSection lead="Accounts sign in with a code sent to their email, with SSO where it’s set up, and with a password while passwords are on.">
                    <form
                        className="flex md:max-w-sm flex-col gap-3"
                        onSubmit={(e) => {
                            e.preventDefault();
                            if (form.processing || locked) return;
                            form.put('/admin/sign-in', { preserveScroll: true, onSuccess: () => form.setDefaults() });
                        }}
                    >
                        <Switch
                            label="Passwords"
                            hint={
                                locked ? (
                                    <>
                                        Set by <code className="font-mono">{passwords.locked}</code>
                                    </>
                                ) : (
                                    'Off hides every password field and button, and keeps passwords for when it’s back on.'
                                )
                            }
                            disabled={locked}
                            checked={form.data.enabled}
                            onChange={(on) => form.setData('enabled', on)}
                        />
                        {mailer === 'log' && (
                            <p className="flex gap-2 text-danger">
                                <TriangleAlert size={14} aria-hidden="true" className="mt-1 flex-none" />
                                <span>
                                    Email isn’t set up (<code className="font-mono">MAIL_MAILER=log</code>), so codes
                                    are only written to the log.{' '}
                                    <code className="font-mono">hectic users:code EMAIL</code> prints one.
                                </span>
                            </p>
                        )}
                        <div>
                            <Button
                                type="submit"
                                variant="primary"
                                disabled={locked || form.processing || !form.isDirty}
                            >
                                Save
                            </Button>
                        </div>
                    </form>
                </PageSection>
            </PageBody>
        </AppShell>
    );
}
