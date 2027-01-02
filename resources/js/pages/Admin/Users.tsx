import { router, useForm, usePage } from '@inertiajs/react';
import { Ban, Ellipsis, KeyRound, Shield, ShieldOff, Undo } from 'lucide-react';
import { CopyValue } from '@/components/CopyValue';
import { emptyText, ListSearch, Pager, searchKey } from '@/components/ListTools';
import { PageBody, PageSection } from '@/components/PageBody';
import { adminSection } from '@/components/shell/sections';
import { Button, IconButton } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { Menu } from '@/components/ui/menu';
import { Person, row, Table } from '@/components/ui/table';
import { AppShell } from '@/layouts/AppShell';
import type { Paged, SharedProps } from '@/types';

interface Account {
    id: number;
    name: string;
    handle: string;
    email: string;
    admin: boolean;
    suspended: boolean;
    password: boolean;
    sso: boolean;
}

interface Props {
    users: Paged<Account>;
    /** Whether people can have a sign-in OTP emailed. */
    codes: boolean;
    q: string;
    me: number;
}

const only = ['users'];

export default function Users({ users, codes, q, me }: Props) {
    const page = usePage<SharedProps>();
    const passwords = page.props.passwords !== false;
    const { password, invited } = page.flash as { password?: { email: string; password: string }; invited?: string };
    const change = (u: Account, data: { admin?: boolean; suspended?: boolean }) =>
        router.patch(`/admin/users/${u.id}`, data, { preserveScroll: true });
    return (
        <AppShell section={adminSection} keys={[searchKey]}>
            <PageBody>
                <PageSection
                    title="Create Account"
                    lead={passwords ? 'Gets a generated password, shown here once.' : undefined}
                >
                    <NewAccount />
                    {invited && (
                        <p role="status">
                            Emailed <span className="font-semibold">{invited}</span> that the account is ready.
                        </p>
                    )}
                    {password && (
                        <div role="status" className="flex md:max-w-sm flex-col gap-2 border border-accent p-3">
                            <span>
                                Password for <span className="font-semibold">{password.email}</span>. Copy it now: it
                                isn't shown again.
                            </span>
                            <CopyValue label="password" value={password.password} />
                        </div>
                    )}
                </PageSection>
                <PageSection>
                    <ListSearch q={q} only={only} label="Search users" />
                    <Table
                        head={['Name', 'Email', 'Sign-in', '']}
                        empty={users.data.length ? undefined : emptyText(q, 'No users.')}
                    >
                        {users.data.map((u) => (
                            <tr key={u.id} className={row}>
                                <td className="pr-4">
                                    <span className={u.suspended ? 'text-mute line-through' : ''}>
                                        <Person name={u.name} handle={u.handle} />
                                    </span>
                                    {u.admin && <span className="ml-2 text-meta text-accent-text">Admin</span>}
                                    {u.suspended && <span className="ml-2 text-meta text-danger">Suspended</span>}
                                </td>
                                <td className="pr-4 text-mute">{u.email}</td>
                                <td className="pr-4 text-mute">
                                    {[codes && 'Email OTP', passwords && u.password && 'Password', u.sso && 'SSO']
                                        .filter(Boolean)
                                        .join(', ')}
                                </td>
                                <td className="w-px text-right">
                                    {u.id === me ? (
                                        <span className="text-meta text-mute">You</span>
                                    ) : (
                                        <Menu
                                            trigger={
                                                <IconButton label={`Actions for ${u.name}`}>
                                                    <Ellipsis size={14} aria-hidden="true" />
                                                </IconButton>
                                            }
                                            actions={[
                                                ...(passwords
                                                    ? [
                                                          {
                                                              label: 'Reset Password',
                                                              icon: KeyRound,
                                                              onSelect: () =>
                                                                  router.post(
                                                                      `/admin/users/${u.id}/password`,
                                                                      {},
                                                                      { preserveScroll: true },
                                                                  ),
                                                          },
                                                      ]
                                                    : []),
                                                {
                                                    label: u.admin ? 'Remove Admin' : 'Make Admin',
                                                    icon: u.admin ? ShieldOff : Shield,
                                                    onSelect: () => change(u, { admin: !u.admin }),
                                                },
                                                {
                                                    label: u.suspended ? 'Restore' : 'Suspend',
                                                    icon: u.suspended ? Undo : Ban,
                                                    danger: !u.suspended,
                                                    separated: true,
                                                    onSelect: () => change(u, { suspended: !u.suspended }),
                                                },
                                            ]}
                                        />
                                    )}
                                </td>
                            </tr>
                        ))}
                    </Table>
                    <Pager page={users} q={q} only={only} />
                </PageSection>
            </PageBody>
        </AppShell>
    );
}

function NewAccount() {
    const form = useForm({ name: '', email: '' });
    return (
        <form
            className="flex flex-wrap items-start gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing)
                    form.post('/admin/users', { preserveScroll: true, onSuccess: () => form.reset() });
            }}
        >
            <div className="w-full md:w-64">
                <Field label="Email" error={form.errors.email}>
                    <TextInput
                        type="email"
                        value={form.data.email}
                        onChange={(e) => form.setData('email', e.target.value)}
                    />
                </Field>
            </div>
            <div className="w-full md:w-48">
                <Field label="Name (optional)" error={form.errors.name}>
                    <TextInput value={form.data.name} onChange={(e) => form.setData('name', e.target.value)} />
                </Field>
            </div>
            <Button type="submit" variant="primary" disabled={form.processing} className="md:mt-6">
                Create Account
            </Button>
        </form>
    );
}
