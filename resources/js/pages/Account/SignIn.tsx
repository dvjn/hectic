import { router, useForm, usePage } from '@inertiajs/react';
import { Ellipsis, Plug, Unplug } from 'lucide-react';
import { Fragment, useState } from 'react';
import { PageBody, PageSection } from '@/components/PageBody';
import { accountSection } from '@/components/shell/sections';
import { ago } from '@/components/time';
import { Button, IconButton } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { Menu } from '@/components/ui/menu';
import { row, Table } from '@/components/ui/table';
import { toast } from '@/components/ui/toast';
import { AppShell } from '@/layouts/AppShell';
import type { SharedProps } from '@/types';

interface Connection {
    id: number;
    name: string;
    connected_at: string;
}

interface Provider {
    name: string;
    /** The slug of the workspace whose provider it is, or '' for the install's. */
    workspace: string;
}

interface Props {
    hasPassword: boolean;
    connected: Connection[];
    available: Provider[];
}

export default function SignIn({ hasPassword, connected, available }: Props) {
    const { passwords } = usePage<SharedProps>().props;
    return (
        <AppShell section={accountSection}>
            <PageBody>
                {passwords !== false && (
                    <PageSection title="Password">
                        <Password hasPassword={hasPassword} />
                    </PageSection>
                )}
                {(connected.length > 0 || available.length > 0) && (
                    <PageSection title="SSO">
                        <SSO
                            hasPassword={hasPassword && passwords !== false}
                            connected={connected}
                            available={available}
                        />
                    </PageSection>
                )}
            </PageBody>
        </AppShell>
    );
}

/** The install's SSO needs no name beside a workspace's. */
function connectLabel(p: Provider) {
    return p.workspace ? `Connect ${p.name} SSO` : 'Connect SSO';
}

function SSO({ hasPassword, connected, available }: Props) {
    const { errors } = usePage<SharedProps>().props;
    const [disconnecting, setDisconnecting] = useState<number | null>(null);
    const [connecting, setConnecting] = useState<Provider | null>(null);
    const [leaving, setLeaving] = useState(false);
    const connect = (p: Provider) => {
        setDisconnecting(null);
        if (hasPassword) {
            setConnecting(p);
            return;
        }
        router.post(
            '/account/sso',
            { workspace: p.workspace },
            { preserveScroll: true, onStart: () => setLeaving(true), onFinish: () => setLeaving(false) },
        );
    };
    return (
        <>
            <Table head={['Provider', 'Connected', '']} empty={connected.length ? undefined : 'Nothing connected yet.'}>
                {connected.map((c) => (
                    <Fragment key={c.id}>
                        <tr className={row}>
                            <td className="py-1 pr-4 font-semibold wrap-anywhere">{c.name}</td>
                            <td
                                className="w-32 pr-4 whitespace-nowrap text-mute"
                                title={new Date(c.connected_at).toLocaleString()}
                            >
                                {ago(c.connected_at)}
                            </td>
                            <td className="w-px text-right">
                                <Menu
                                    trigger={
                                        <IconButton label={`Actions for ${c.name}`}>
                                            <Ellipsis size={14} aria-hidden="true" />
                                        </IconButton>
                                    }
                                    actions={[
                                        {
                                            label: 'Disconnect',
                                            icon: Unplug,
                                            danger: true,
                                            onSelect: () => {
                                                setConnecting(null);
                                                setDisconnecting(c.id);
                                            },
                                        },
                                    ]}
                                />
                            </td>
                        </tr>
                        {disconnecting === c.id && (
                            <tr>
                                <td colSpan={3} className="py-2">
                                    <Confirm
                                        disconnect={c.id}
                                        hasPassword={hasPassword}
                                        onClose={() => setDisconnecting(null)}
                                    />
                                </td>
                            </tr>
                        )}
                    </Fragment>
                ))}
            </Table>
            {errors.sso && (
                <p role="alert" className="text-danger">
                    {errors.sso}
                </p>
            )}
            {connecting ? (
                <Confirm
                    key={connecting.workspace}
                    connect={connecting.workspace}
                    label={connectLabel(connecting)}
                    hasPassword={hasPassword}
                    onClose={() => setConnecting(null)}
                />
            ) : (
                available.length > 0 && (
                    <div className="flex flex-wrap gap-2">
                        {available.map((p) => (
                            <Button key={p.workspace} disabled={leaving} onClick={() => connect(p)}>
                                <Plug size={14} aria-hidden="true" />
                                {connectLabel(p)}
                            </Button>
                        ))}
                    </div>
                )
            )}
        </>
    );
}

/** Confirms connecting a workspace's SSO (the install's for ''), or disconnecting one by id. */
function Confirm({
    connect,
    disconnect,
    label = '',
    hasPassword,
    onClose,
}: {
    connect?: string;
    disconnect?: number;
    label?: string;
    hasPassword: boolean;
    onClose: () => void;
}) {
    const form = useForm({ workspace: connect ?? '', current_password: '' });
    const { disconnect: refused } = form.errors as Record<string, string | undefined>;
    const button = hasPassword ? 'md:mt-6' : '';
    return (
        <form
            className="flex flex-wrap items-start gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (form.processing) return;
                const options = { preserveScroll: true, onError: () => form.reset('current_password') };
                if (disconnect) form.delete(`/account/sso/${disconnect}`, { ...options, onSuccess: onClose });
                else form.post('/account/sso', options);
            }}
        >
            {hasPassword && (
                <div className="w-full md:w-64">
                    <Field label="Current password" error={form.errors.current_password}>
                        <TextInput
                            type="password"
                            autoComplete="current-password"
                            autoFocus
                            value={form.data.current_password}
                            onChange={(e) => form.setData('current_password', e.target.value)}
                        />
                    </Field>
                </div>
            )}
            <Button
                type="submit"
                variant={disconnect ? 'danger' : 'primary'}
                disabled={form.processing}
                className={button}
            >
                {disconnect ? 'Disconnect' : label}
            </Button>
            <Button variant="ghost" onClick={onClose} className={button}>
                Cancel
            </Button>
            {refused && (
                <p role="alert" className="w-full text-danger">
                    {refused}
                </p>
            )}
        </form>
    );
}

function Password({ hasPassword }: { hasPassword: boolean }) {
    const form = useForm({ current_password: '', password: '', password_confirmation: '' });
    return (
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
            {!hasPassword && <p className="text-mute">No password yet.</p>}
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
    );
}
