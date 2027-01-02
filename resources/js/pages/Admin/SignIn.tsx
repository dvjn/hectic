import { useForm } from '@inertiajs/react';
import { TriangleAlert } from 'lucide-react';
import type { ReactNode } from 'react';
import { CopyValue } from '@/components/CopyValue';
import { PageBody, PageSection } from '@/components/PageBody';
import { ReadOnly } from '@/components/ReadOnly';
import { adminSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Field, TextInput } from '@/components/ui/field';
import { Switch } from '@/components/ui/switch';
import { AppShell } from '@/layouts/AppShell';

interface Way {
    enabled: boolean;
    /** The environment variable that sets it, if one does. */
    locked: string;
}

type Setting = 'issuer' | 'client_id' | 'client_secret' | 'redirect_uri' | 'auto_provision' | 'domains' | 'enabled';

const providerSettings: Setting[] = ['issuer', 'client_id', 'client_secret', 'auto_provision', 'domains'];

interface InstallSSO {
    issuer: string;
    client_id: string;
    secret_set: boolean;
    redirect_uri: string;
    auto_provision: boolean;
    domains: string;
    /** The environment variable of each setting the environment sets. */
    locked: Partial<Record<Setting, string>>;
    read_only: boolean;
    enabled: boolean;
    /** Whether the provider has all it needs to sign people in. */
    configured: boolean;
    /** Whether any of it is saved here, rather than set by the environment. */
    stored: boolean;
}

interface Props {
    passwords: Way;
    codes: Way;
    sso: InstallSSO;
    /** Whether codes go out though they're off, since there's no other way in. */
    fallback: boolean;
    /** The mailer that sends sign-in codes: `log` sends none. */
    mailer: string;
}

export default function SignIn(props: Props) {
    const { passwords, codes, sso } = props;
    const readOnly = passwords.locked !== '' && codes.locked !== '' && sso.read_only;
    return (
        <AppShell section={adminSection} actions={readOnly && <ReadOnly why="Set by the environment" />}>
            <PageBody>
                <PageSection>
                    <Ways {...props} readOnly={readOnly} />
                </PageSection>
            </PageBody>
        </AppShell>
    );
}

/** Whether there is a provider, saved here or set by the environment. */
function saved(sso: InstallSSO) {
    return sso.stored || sso.configured || providerSettings.some((s) => sso.locked[s]);
}

/** Says which environment variable sets a setting, so it can't be changed here. */
function SetBy({ variable }: { variable: string }) {
    return (
        <>
            Set by <code className="font-mono">{variable}</code>
        </>
    );
}

function Ways({ passwords, codes, sso, fallback, mailer, readOnly }: Props & { readOnly: boolean }) {
    const { locked } = sso;
    const form = useForm({
        passwords: passwords.enabled,
        codes: codes.enabled,
        sso: saved(sso) || locked.enabled ? sso.enabled : false,
        issuer: sso.issuer,
        client_id: sso.client_id,
        client_secret: '',
        auto_provision: sso.auto_provision,
        domains: sso.domains,
    });
    const hint = (setting: Setting, otherwise?: string) =>
        locked[setting] ? <SetBy variable={locked[setting]} /> : otherwise;
    return (
        <form
            className="flex md:max-w-sm flex-col gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (form.processing || readOnly) return;
                form.put('/admin/sign-in', {
                    preserveScroll: true,
                    onSuccess: () => {
                        form.setDefaults({ ...form.data, client_secret: '' });
                        form.setData('client_secret', '');
                    },
                });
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
            {fallback && <Warning>SSO is off, so email codes still work.</Warning>}
            {mailer === 'log' && (form.data.codes || fallback) && (
                <Warning>Email hasn’t been set up, so codes will only be logged.</Warning>
            )}
            <Switch
                label="SSO"
                hint={hint('enabled')}
                disabled={!!locked.enabled}
                checked={form.data.sso}
                onChange={(on) => form.setData('sso', on)}
            />
            {form.data.sso && (
                <>
                    <div className="flex flex-col gap-1">
                        <CopyValue caption="Redirect URI" label="redirect URI" value={sso.redirect_uri} />
                        {locked.redirect_uri && (
                            <span className="text-meta text-mute">
                                <SetBy variable={locked.redirect_uri} />
                            </span>
                        )}
                    </div>
                    <Field label="Issuer URL" hint={hint('issuer')} error={form.errors.issuer}>
                        <TextInput
                            placeholder="https://"
                            disabled={!!locked.issuer}
                            value={form.data.issuer}
                            onChange={(e) => form.setData('issuer', e.target.value)}
                        />
                    </Field>
                    <Field label="Client ID" hint={hint('client_id')} error={form.errors.client_id}>
                        <TextInput
                            disabled={!!locked.client_id}
                            value={form.data.client_id}
                            onChange={(e) => form.setData('client_id', e.target.value)}
                        />
                    </Field>
                    <Field
                        label="Client secret"
                        hint={hint('client_secret', sso.secret_set ? 'Set. Blank keeps it.' : 'Not set.')}
                        error={form.errors.client_secret}
                    >
                        <TextInput
                            type="password"
                            autoComplete="off"
                            disabled={!!locked.client_secret}
                            value={form.data.client_secret}
                            onChange={(e) => form.setData('client_secret', e.target.value)}
                        />
                    </Field>
                    <Field
                        label="Domains"
                        hint={hint(
                            'domains',
                            'Email domains that sign in here, separated by commas. Blank is every email not on a workspace’s verified domain.',
                        )}
                        error={form.errors.domains}
                    >
                        <TextInput
                            placeholder="example.com"
                            disabled={!!locked.domains}
                            value={form.data.domains}
                            onChange={(e) => form.setData('domains', e.target.value)}
                        />
                    </Field>
                    <Checkbox
                        label="Auto-provision accounts"
                        hint={hint(
                            'auto_provision',
                            'Someone the provider signs in gets an account, if no account uses their email. Turn on only for a provider that lets in just the people you intend.',
                        )}
                        disabled={!!locked.auto_provision}
                        checked={form.data.auto_provision}
                        onChange={(on) => form.setData('auto_provision', on)}
                    />
                </>
            )}
            {form.errors.codes && (
                <p role="alert" className="text-danger">
                    {form.errors.codes}
                </p>
            )}
            <div>
                <Button type="submit" variant="primary" disabled={readOnly || form.processing || !form.isDirty}>
                    Save
                </Button>
            </div>
        </form>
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
