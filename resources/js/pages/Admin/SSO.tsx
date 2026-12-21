import { router, useForm } from '@inertiajs/react';
import { CopyValue } from '@/components/CopyValue';
import { PageBody, PageSection } from '@/components/PageBody';
import { ReadOnly } from '@/components/ReadOnly';
import { adminSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Switch } from '@/components/ui/switch';
import { Field, TextInput } from '@/components/ui/field';
import { AppShell } from '@/layouts/AppShell';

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

export default function SSO({ sso }: { sso: InstallSSO }) {
    return (
        <AppShell section={adminSection} actions={sso.read_only && <ReadOnly why="Set by the environment" />}>
            <PageBody>
                <Provider key={saved(sso) ? 'saved' : 'new'} sso={sso} />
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

function Provider({ sso }: { sso: InstallSSO }) {
    const { locked } = sso;
    const form = useForm({
        issuer: sso.issuer,
        client_id: sso.client_id,
        client_secret: '',
        auto_provision: sso.auto_provision,
        domains: sso.domains,
        enabled: saved(sso) || locked.enabled ? sso.enabled : false,
    });
    const open = saved(sso) || form.data.enabled;
    const hint = (setting: Setting, otherwise?: string) =>
        locked[setting] ? <SetBy variable={locked[setting]} /> : otherwise;
    return (
        <PageSection lead="This install's own OpenID Connect provider. Workspaces add theirs in their settings.">
            <form
                className="flex md:max-w-sm flex-col gap-3"
                onSubmit={(e) => {
                    e.preventDefault();
                    if (form.processing || sso.read_only) return;
                    form.put('/admin/sso', {
                        preserveScroll: true,
                        onSuccess: () => {
                            form.setDefaults({ ...form.data, client_secret: '' });
                            form.setData('client_secret', '');
                        },
                    });
                }}
            >
                <Switch
                    label="SSO"
                    hint={hint('enabled')}
                    disabled={!!locked.enabled}
                    checked={form.data.enabled}
                    onChange={(on) => form.setData('enabled', on)}
                />
                {open && (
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
                            label="Create accounts"
                            hint={hint(
                                'auto_provision',
                                'Someone the provider signs in gets an account, if no account uses their email. Turn on only for a provider that lets in just the people you intend.',
                            )}
                            disabled={!!locked.auto_provision}
                            checked={form.data.auto_provision}
                            onChange={(on) => form.setData('auto_provision', on)}
                        />
                        <div className="flex gap-2">
                            <Button
                                type="submit"
                                variant="primary"
                                disabled={sso.read_only || form.processing || (saved(sso) && !form.isDirty)}
                            >
                                {saved(sso) ? 'Save' : 'Add Provider'}
                            </Button>
                            {sso.stored && (
                                <Button
                                    variant="danger"
                                    onClick={() => router.delete('/admin/sso', { preserveScroll: true })}
                                >
                                    Remove Provider
                                </Button>
                            )}
                        </div>
                    </>
                )}
            </form>
        </PageSection>
    );
}
