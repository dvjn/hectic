import { Link } from '@inertiajs/react';
import { Plus } from 'lucide-react';
import { useState } from 'react';
import { emptyText, ListSearch, Pager, searchKey } from '@/components/ListTools';
import { PageBody, PageSection } from '@/components/PageBody';
import { NewWorkspaceDialog } from '@/components/shell/NameDialog';
import { accountSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { focusRing } from '@/components/ui/styles';
import { row, Table } from '@/components/ui/table';
import { AppShell } from '@/layouts/AppShell';
import type { Paged } from '@/types';

interface Props {
    memberships: Paged<{ name: string; slug: string }>;
    q: string;
}

const only = ['memberships'];

export default function Index({ memberships, q }: Props) {
    const [creating, setCreating] = useState(false);
    return (
        <AppShell
            section={accountSection}
            keys={[searchKey]}
            actions={
                <Button variant="primary" onClick={() => setCreating(true)}>
                    <Plus size={14} aria-hidden="true" />
                    New Workspace
                </Button>
            }
        >
            <PageBody>
                <PageSection>
                    <ListSearch q={q} only={only} label="Search workspaces" />
                    <Table
                        head={['Name']}
                        empty={memberships.data.length ? undefined : emptyText(q, "You aren't in a workspace yet.")}
                    >
                        {memberships.data.map((w) => (
                            <tr key={w.slug} className={row}>
                                <td className="pr-4">
                                    <Link
                                        href={`/w/${w.slug}`}
                                        className={`font-semibold hover:text-accent-text ${focusRing}`}
                                    >
                                        {w.name}
                                    </Link>
                                </td>
                            </tr>
                        ))}
                    </Table>
                    <Pager page={memberships} q={q} only={only} />
                </PageSection>
            </PageBody>
            <NewWorkspaceDialog open={creating} onClose={() => setCreating(false)} />
        </AppShell>
    );
}
