import { router, useForm } from '@inertiajs/react';
import { Trash } from 'lucide-react';
import { useState } from 'react';
import { CopyValue } from '@/components/CopyValue';
import { PageBody, PageSection } from '@/components/PageBody';
import { workspaceSection } from '@/components/shell/sections';
import { Button, IconButton } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Field, TextInput } from '@/components/ui/field';
import { Select } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { AppShell } from '@/layouts/AppShell';
import type { Shell, WorkspaceRole } from '@/types';

interface Provider {
    issuer: string;
    client_id: string;
    join_role: WorkspaceRole;
    require_sso: boolean;
    enabled: boolean;
}

interface Domain {
    id: number;
    domain: string;
    verified: boolean;
    failing: boolean;
    record: string;
    value: string;
}

interface Props extends Shell {
    provider: Provider | null;
    domains: Domain[];
    callback: string;
}

const roles = [
    { value: 'admin', label: 'Admin' },
    { value: 'member', label: 'Member' },
];

export default function SSO({ provider, domains, callback, workspace }: Props) {
    const base = `/w/${workspace.slug}/settings`;
    return (
        <AppShell section={workspaceSection(workspace.slug)}>
            <PageBody>
                <ProviderForm key={provider ? 'saved' : 'new'} base={base} provider={provider} callback={callback} />
                <Domains base={base} domains={domains} />
            </PageBody>
        </AppShell>
    );
}

function ProviderForm({ base, provider, callback }: { base: string; provider: Provider | null; callback: string }) {
    const form = useForm({
        issuer: provider?.issuer ?? '',
        client_id: provider?.client_id ?? '',
        client_secret: '',
        join_role: provider?.join_role ?? 'member',
        require_sso: provider?.require_sso ?? false,
        enabled: provider?.enabled ?? false,
    });
    const open = !!provider || form.data.enabled;
    return (
        <PageSection title="Provider" lead="An OpenID Connect provider.">
            <form
                className="flex md:max-w-sm flex-col gap-3"
                onSubmit={(e) => {
                    e.preventDefault();
                    if (form.processing) return;
                    form.put(`${base}/sso`, {
                        preserveScroll: true,
                        onSuccess: () => {
                            form.setDefaults({ ...form.data, client_secret: '' });
                            form.setData('client_secret', '');
                        },
                    });
                }}
            >
                <Switch label="SSO" checked={form.data.enabled} onChange={(on) => form.setData('enabled', on)} />
                {open && (
                    <>
                        <CopyValue caption="Redirect URI" label="redirect URI" value={callback} />
                        <Field label="Issuer URL" error={form.errors.issuer}>
                            <TextInput
                                placeholder="https://"
                                value={form.data.issuer}
                                onChange={(e) => form.setData('issuer', e.target.value)}
                            />
                        </Field>
                        <Field label="Client ID" error={form.errors.client_id}>
                            <TextInput
                                value={form.data.client_id}
                                onChange={(e) => form.setData('client_id', e.target.value)}
                            />
                        </Field>
                        <Field
                            label="Client secret"
                            hint={provider ? 'Saved. Blank keeps it.' : undefined}
                            error={form.errors.client_secret}
                        >
                            <TextInput
                                type="password"
                                autoComplete="off"
                                value={form.data.client_secret}
                                onChange={(e) => form.setData('client_secret', e.target.value)}
                            />
                        </Field>
                        <Field
                            label="New people join as"
                            hint="The role of people who first sign in through the provider."
                            error={form.errors.join_role}
                        >
                            <Select
                                options={roles}
                                value={form.data.join_role}
                                onChange={(v) => v && form.setData('join_role', v as WorkspaceRole)}
                            />
                        </Field>
                        <Checkbox
                            label="Require SSO"
                            hint="Members open this workspace only after signing in through the provider. Its admins and instance admins can still use a password."
                            checked={form.data.require_sso}
                            onChange={(on) => form.setData('require_sso', on)}
                        />
                        <div className="flex gap-2">
                            <Button
                                type="submit"
                                variant="primary"
                                disabled={form.processing || (!!provider && !form.isDirty)}
                            >
                                {provider ? 'Save' : 'Add Provider'}
                            </Button>
                            {provider && (
                                <Button
                                    variant="danger"
                                    onClick={() => router.delete(`${base}/sso`, { preserveScroll: true })}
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

function Domains({ base, domains }: { base: string; domains: Domain[] }) {
    const form = useForm({ domain: '' });
    const [verifying, setVerifying] = useState<number | null>(null);
    const [failed, setFailed] = useState<{ id: number; message: string } | null>(null);
    const verify = (d: Domain) => {
        setVerifying(d.id);
        setFailed(null);
        router.post(
            `${base}/domains/${d.id}/verify`,
            {},
            {
                preserveScroll: true,
                onError: (e) => setFailed({ id: d.id, message: e.verify ?? '' }),
                onFinish: () => setVerifying(null),
            },
        );
    };
    return (
        <PageSection
            title="Domains"
            lead="People whose email is on a verified domain sign in through the provider. Each domain is verified with a DNS record."
        >
            <form
                className="flex flex-wrap items-start gap-3"
                onSubmit={(e) => {
                    e.preventDefault();
                    if (form.processing) return;
                    form.post(`${base}/domains`, { preserveScroll: true, onSuccess: () => form.reset() });
                }}
            >
                <div className="w-full md:w-64">
                    <Field label="Domain" error={form.errors.domain}>
                        <TextInput
                            placeholder="example.com"
                            value={form.data.domain}
                            onChange={(e) => form.setData('domain', e.target.value)}
                        />
                    </Field>
                </div>
                <Button type="submit" disabled={form.processing} className="md:mt-6">
                    Add Domain
                </Button>
            </form>
            <ul className="flex flex-col border-t border-line">
                {domains.map((d) => (
                    <li key={d.id} className="flex flex-col gap-2 border-b border-line py-2">
                        <div className="flex h-control items-center gap-3">
                            <span className="font-semibold">{d.domain}</span>
                            {!d.verified ? (
                                <span className="text-mute">Unverified</span>
                            ) : d.failing ? (
                                <span className="text-danger">Record missing</span>
                            ) : (
                                <span className="text-accent-text">Verified</span>
                            )}
                            <span className="flex-1" />
                            {!d.verified && (
                                <Button disabled={verifying === d.id} onClick={() => verify(d)}>
                                    Verify
                                </Button>
                            )}
                            <IconButton
                                label={`Remove ${d.domain}`}
                                onClick={() => router.delete(`${base}/domains/${d.id}`, { preserveScroll: true })}
                            >
                                <Trash size={14} aria-hidden="true" />
                            </IconButton>
                        </div>
                        <div className="flex flex-col gap-2 pb-1">
                            <p className="text-mute">
                                {d.failing
                                    ? 'The TXT record is missing. Restore it, or the domain becomes unverified.'
                                    : d.verified
                                      ? 'Keep this TXT record: it is checked daily.'
                                      : 'Add this TXT record at your DNS host, then verify.'}
                            </p>
                            <div className="grid grid-cols-2 gap-3">
                                <CopyValue caption="Name" label="record name" value={d.record} />
                                <CopyValue caption="Value" label="record value" value={d.value} />
                            </div>
                        </div>
                        {failed?.id === d.id && (
                            <p role="alert" className="text-danger">
                                {failed.message}
                            </p>
                        )}
                    </li>
                ))}
            </ul>
        </PageSection>
    );
}
