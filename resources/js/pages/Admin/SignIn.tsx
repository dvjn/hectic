import { useForm } from '@inertiajs/react';
import { TriangleAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import { PageBody, PageSection } from '@/components/PageBody';
import { ReadOnly } from '@/components/ReadOnly';
import { adminSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Switch } from '@/components/ui/switch';
import { AppShell } from '@/layouts/AppShell';

interface Way {
    enabled: boolean;
    /** The environment variable that sets it, if one does. */
    locked: string;
}

interface Props {
    passwords: Way;
    codes: Way;
    /** Whether codes go out though they're off, since there's no other way in. */
    fallback: boolean;
    /** The mailer that sends sign-in codes: `log` sends none. */
    mailer: string;
}

export default function SignIn({ passwords, codes, fallback, mailer }: Props) {
    const form = useForm({ passwords: passwords.enabled, codes: codes.enabled });
    const locked = passwords.locked !== '' && codes.locked !== '';
    return (
        <AppShell section={adminSection} actions={locked && <ReadOnly why="Set by the environment" />}>
            <PageBody>
                <PageSection>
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
                            hint={passwords.locked && <SetBy variable={passwords.locked} />}
                            disabled={passwords.locked !== ''}
                            checked={form.data.passwords}
                            onChange={(on) => form.setData('passwords', on)}
                        />
                        <Switch
                            label="Email codes"
                            hint={codes.locked && <SetBy variable={codes.locked} />}
                            disabled={codes.locked !== ''}
                            checked={form.data.codes}
                            onChange={(on) => form.setData('codes', on)}
                        />
                        {form.errors.codes && (
                            <p role="alert" className="text-danger">
                                {form.errors.codes}
                            </p>
                        )}
                        {fallback && <Warning>SSO is off, so email codes still work.</Warning>}
                        {mailer === 'log' && (form.data.codes || fallback) && (
                            <Warning>Email hasn’t been set up, so codes will only be logged.</Warning>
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

function SetBy({ variable }: { variable: string }) {
    return (
        <>
            Set by <code className="font-mono">{variable}</code>
        </>
    );
}

function Warning({ children }: { children: ReactNode }) {
    return (
        <p className="flex gap-2 text-danger">
            <TriangleAlert size={14} aria-hidden="true" className="mt-1 flex-none" />
            <span>{children}</span>
        </p>
    );
}
