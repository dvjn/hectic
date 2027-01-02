import { router } from '@inertiajs/react';
import { useState } from 'react';
import { emptyText, ListSearch, Pager, searchKey } from '@/components/ListTools';
import { PageBody, PageSection } from '@/components/PageBody';
import { adminSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { row, Table } from '@/components/ui/table';
import { AppShell } from '@/layouts/AppShell';
import type { Paged } from '@/types';

interface Claim {
    id: number;
    domain: string;
    workspace: string;
    verified_at: string | null;
    failing_since: string | null;
}

const only = ['claims'];

export default function Domains({ claims, q }: { claims: Paged<Claim>; q: string }) {
    const [failed, setFailed] = useState<{ id: number; message: string } | null>(null);
    const act = (c: Claim, action: 'verify' | 'revoke') => {
        setFailed(null);
        router.post(
            `/admin/domains/${c.id}/${action}`,
            {},
            { preserveScroll: true, onError: (e) => setFailed({ id: c.id, message: e.verify ?? '' }) },
        );
    };
    return (
        <AppShell section={adminSection} keys={[searchKey]}>
            <PageBody>
                <PageSection lead="Email domains workspaces claim for SSO. Verify skips the DNS check, for a domain whose DNS this instance can't see. Revoke takes a domain back from a workspace.">
                    <ListSearch q={q} only={only} label="Search domains" />
                    <Table
                        head={['Domain', 'Workspace', 'Status', '']}
                        empty={claims.data.length ? undefined : emptyText(q, 'No workspace has claimed a domain.')}
                    >
                        {claims.data.map((c) => (
                            <tr key={c.id} className={row}>
                                <td className="pr-4 font-semibold">{c.domain}</td>
                                <td className="pr-4 text-mute">{c.workspace}</td>
                                <td className="pr-4">
                                    {failed?.id === c.id ? (
                                        <span role="alert" className="text-danger">
                                            {failed.message}
                                        </span>
                                    ) : !c.verified_at ? (
                                        <span className="text-mute">Unverified</span>
                                    ) : c.failing_since ? (
                                        <span className="text-danger">Record missing</span>
                                    ) : (
                                        <span className="text-accent-text">Verified</span>
                                    )}
                                </td>
                                <td className="w-px text-right whitespace-nowrap">
                                    {c.verified_at ? (
                                        <Button variant="danger" onClick={() => act(c, 'revoke')}>
                                            Revoke
                                        </Button>
                                    ) : (
                                        <Button onClick={() => act(c, 'verify')}>Verify</Button>
                                    )}
                                </td>
                            </tr>
                        ))}
                    </Table>
                    <Pager page={claims} q={q} only={only} />
                </PageSection>
            </PageBody>
        </AppShell>
    );
}
