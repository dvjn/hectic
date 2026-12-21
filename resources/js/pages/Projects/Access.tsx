import { router } from '@inertiajs/react';
import { emptyText, ListSearch, Pager, searchKey } from '@/components/ListTools';
import { PageBody, PageSection } from '@/components/PageBody';
import { Field } from '@/components/ui/field';
import { Select } from '@/components/ui/select';
import { Person, row, Table } from '@/components/ui/table';
import { projectSection } from '@/components/shell/sections';
import { AppShell } from '@/layouts/AppShell';
import type { Paged, ProjectRole, Shell, WorkspaceRole } from '@/types';

interface Member {
    id: number;
    name: string;
    handle: string;
    workspace: WorkspaceRole;
    project: ProjectRole | null;
}

interface Props extends Shell {
    restricted: boolean;
    members: Paged<Member>;
    q: string;
}

const roles = [
    { value: 'viewer', label: 'Viewer' },
    { value: 'editor', label: 'Editor' },
    { value: 'maintainer', label: 'Maintainer' },
];

const access = [
    { value: 'open', label: 'Open' },
    { value: 'restricted', label: 'Restricted' },
];

const only = ['members'];

export default function Access({ restricted, members, q, ...shell }: Props) {
    const at = `/w/${shell.workspace.slug}/${shell.current}`;
    const setRole = (m: Member, role: string | null) =>
        role
            ? router.put(`${at}/members/${m.id}`, { role }, { preserveScroll: true })
            : router.delete(`${at}/members/${m.id}`, { preserveScroll: true });
    return (
        <AppShell section={projectSection(shell)} keys={[searchKey]}>
            <PageBody>
                <div className="w-full md:w-64">
                    <Field
                        label="Project is"
                        hint={
                            restricted
                                ? 'Only people with a role below can open it.'
                                : 'Every workspace member edits it, unless given another role below.'
                        }
                    >
                        <Select
                            options={access}
                            value={restricted ? 'restricted' : 'open'}
                            onChange={(v) =>
                                router.patch(
                                    `${at}/access`,
                                    { restricted: v === 'restricted' },
                                    { preserveScroll: true },
                                )
                            }
                        />
                    </Field>
                </div>
                <PageSection
                    title="Roles"
                    lead="Viewers read, editors change work items, maintainers also configure the project. Workspace admins are always maintainers."
                >
                    <ListSearch q={q} only={only} label="Search members" />
                    <Table
                        head={['Name', 'Role']}
                        empty={members.data.length ? undefined : emptyText(q, 'No members.')}
                    >
                        {members.data.map((m) => (
                            <tr key={m.id} className={row}>
                                <td className="pr-4">
                                    <Person name={m.name} handle={m.handle} />
                                </td>
                                <td className="w-56">
                                    {m.workspace === 'member' ? (
                                        <Select
                                            clearable
                                            placeholder={restricted ? 'No access' : 'Editor (default)'}
                                            label={`Role of ${m.name}`}
                                            options={roles}
                                            value={m.project}
                                            onChange={(role) => setRole(m, role)}
                                        />
                                    ) : (
                                        <span className="px-2 text-mute">Maintainer (workspace {m.workspace})</span>
                                    )}
                                </td>
                            </tr>
                        ))}
                    </Table>
                    <Pager page={members} q={q} only={only} />
                </PageSection>
            </PageBody>
        </AppShell>
    );
}
