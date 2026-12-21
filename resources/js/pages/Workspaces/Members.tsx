import { router, useForm, usePage } from '@inertiajs/react';
import { LogOut, ShieldOff, Trash } from 'lucide-react';
import { Fragment, useState } from 'react';
import { emptyText, ListSearch, Pager, searchKey } from '@/components/ListTools';
import { PageBody, PageSection } from '@/components/PageBody';
import { workspaceSection } from '@/components/shell/sections';
import { Button, IconButton } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { Select } from '@/components/ui/select';
import { Person, row, Table } from '@/components/ui/table';
import { AppShell } from '@/layouts/AppShell';
import type { Paged, Shell, WorkspaceRole } from '@/types';

interface Member {
    id: number;
    name: string;
    handle: string;
    email: string;
    role: WorkspaceRole;
}

interface Props extends Shell {
    members: Paged<Member>;
    q: string;
    me: number;
}

const roles = [
    { value: 'admin', label: 'Admin' },
    { value: 'member', label: 'Member' },
];

const only = ['members'];

export default function Members({ members, q, me, workspace }: Props) {
    const at = `/w/${workspace.slug}/settings/members`;
    const { errors } = usePage().props;
    const [acted, setActed] = useState<number | null>(null);
    const [confirming, setConfirming] = useState<'demote' | 'leave' | null>(null);
    const act = (m: Member, change: (options: { preserveScroll: true; onFinish: () => void }) => void) => {
        setActed(m.id);
        change({ preserveScroll: true, onFinish: () => setConfirming(null) });
    };
    return (
        <AppShell section={workspaceSection(workspace.slug)} keys={[searchKey]}>
            <PageBody>
                <PageSection
                    title="Add Member"
                    lead="Admins manage members and settings, maintain every project, and can delete the workspace. A workspace always keeps one. Members create projects, and work in open ones and the restricted ones they're added to."
                >
                    <AddMember at={at} />
                </PageSection>
                <PageSection>
                    <ListSearch q={q} only={only} label="Search members" />
                    <Table
                        head={['Name', 'Email', 'Role', '']}
                        empty={members.data.length ? undefined : emptyText(q, 'No members.')}
                    >
                        {members.data.map((m) => {
                            const error = acted === m.id ? (errors.role ?? errors.member) : undefined;
                            return (
                                <Fragment key={m.id}>
                                    <tr className={row}>
                                        <td className="pr-4">
                                            <Person name={m.name} handle={m.handle} />
                                        </td>
                                        <td className="pr-4 text-mute">{m.email}</td>
                                        <td className="w-40 pr-2">
                                            <Select
                                                label={`Role of ${m.name}`}
                                                options={roles}
                                                value={m.role}
                                                onChange={(role) => {
                                                    if (!role || role === m.role) return;
                                                    if (m.id === me && role === 'member') {
                                                        setConfirming('demote');
                                                        return;
                                                    }
                                                    act(m, (o) => router.patch(`${at}/${m.id}`, { role }, o));
                                                }}
                                            />
                                        </td>
                                        <td className="w-px">
                                            <IconButton
                                                label={`Remove ${m.name}`}
                                                onClick={() =>
                                                    m.id === me
                                                        ? setConfirming('leave')
                                                        : act(m, (o) => router.delete(`${at}/${m.id}`, o))
                                                }
                                            >
                                                <Trash size={14} aria-hidden="true" />
                                            </IconButton>
                                        </td>
                                    </tr>
                                    {m.id === me && confirming && (
                                        <tr>
                                            <td colSpan={4} className="pb-2">
                                                <div className="flex items-center gap-3">
                                                    {confirming === 'demote' ? (
                                                        <Button
                                                            variant="danger"
                                                            onClick={() =>
                                                                act(m, (o) =>
                                                                    router.patch(
                                                                        `${at}/${m.id}`,
                                                                        { role: 'member' },
                                                                        o,
                                                                    ),
                                                                )
                                                            }
                                                        >
                                                            <ShieldOff size={14} aria-hidden="true" />
                                                            Make Yourself Member
                                                        </Button>
                                                    ) : (
                                                        <Button
                                                            variant="danger"
                                                            onClick={() =>
                                                                act(m, (o) => router.delete(`${at}/${m.id}`, o))
                                                            }
                                                        >
                                                            <LogOut size={14} aria-hidden="true" />
                                                            Leave {workspace.name}
                                                        </Button>
                                                    )}
                                                    <Button variant="ghost" onClick={() => setConfirming(null)}>
                                                        Cancel
                                                    </Button>
                                                    {confirming === 'demote' && (
                                                        <span className="text-mute">You lose Workspace Settings.</span>
                                                    )}
                                                </div>
                                            </td>
                                        </tr>
                                    )}
                                    {error && (
                                        <tr>
                                            <td colSpan={4} className="pb-2">
                                                <p role="alert" className="text-danger">
                                                    {error}
                                                </p>
                                            </td>
                                        </tr>
                                    )}
                                </Fragment>
                            );
                        })}
                    </Table>
                    <Pager page={members} q={q} only={only} />
                </PageSection>
            </PageBody>
        </AppShell>
    );
}

function AddMember({ at }: { at: string }) {
    const form = useForm({ email: '', role: 'member' });
    return (
        <form
            className="flex flex-wrap items-start gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing) form.post(at, { preserveScroll: true, onSuccess: () => form.reset() });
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
            <div className="w-40">
                <Field label="Role" error={form.errors.role}>
                    <Select
                        options={roles}
                        value={form.data.role}
                        onChange={(role) => role && form.setData('role', role)}
                    />
                </Field>
            </div>
            <Button type="submit" variant="primary" disabled={form.processing} className="mt-6">
                Add Member
            </Button>
        </form>
    );
}
