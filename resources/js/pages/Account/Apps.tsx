import { router } from '@inertiajs/react';
import { Ellipsis, Unplug } from 'lucide-react';
import { useState } from 'react';
import { CopyValue } from '@/components/CopyValue';
import { PageBody, PageSection } from '@/components/PageBody';
import { accountSection } from '@/components/shell/sections';
import { ago } from '@/components/time';
import { Button, IconButton } from '@/components/ui/button';
import { Menu } from '@/components/ui/menu';
import { row, Table } from '@/components/ui/table';
import { AppShell } from '@/layouts/AppShell';

interface App {
    id: number;
    name: string;
    logo: string | null;
    connected_at: string;
    last_used_at: string | null;
}

export default function Apps({ apps, mcp }: { apps: App[]; mcp: string }) {
    const [disconnecting, setDisconnecting] = useState<number | null>(null);
    return (
        <AppShell section={accountSection}>
            <PageBody>
                <PageSection lead="Apps you let act as you, in every workspace you're in. Disconnecting one ends its access at once.">
                    <Table
                        head={['App', 'Connected', 'Last used', '']}
                        empty={apps.length ? undefined : 'No apps yet.'}
                    >
                        {apps.map((a) => (
                            <tr key={a.id} className={row}>
                                <td className="pr-4">
                                    <span className="flex items-center gap-2 font-semibold">
                                        {a.logo && <img src={a.logo} alt="" className="size-4" />}
                                        {a.name}
                                    </span>
                                </td>
                                <td className="w-32 pr-4 text-mute" title={new Date(a.connected_at).toLocaleString()}>
                                    {ago(a.connected_at)}
                                </td>
                                <td
                                    className="w-32 pr-4 text-mute"
                                    title={a.last_used_at ? new Date(a.last_used_at).toLocaleString() : undefined}
                                >
                                    {a.last_used_at ? ago(a.last_used_at) : 'Never'}
                                </td>
                                <td className="w-px text-right whitespace-nowrap">
                                    {disconnecting === a.id ? (
                                        <span className="flex justify-end gap-2">
                                            <Button
                                                variant="danger"
                                                onClick={() =>
                                                    router.delete(`/account/apps/${a.id}`, {
                                                        preserveScroll: true,
                                                        onSuccess: () => setDisconnecting(null),
                                                    })
                                                }
                                            >
                                                Disconnect {a.name}
                                            </Button>
                                            <Button variant="ghost" onClick={() => setDisconnecting(null)}>
                                                Cancel
                                            </Button>
                                        </span>
                                    ) : (
                                        <Menu
                                            trigger={
                                                <IconButton label={`Actions for ${a.name}`}>
                                                    <Ellipsis size={14} aria-hidden="true" />
                                                </IconButton>
                                            }
                                            actions={[
                                                {
                                                    label: 'Disconnect',
                                                    icon: Unplug,
                                                    danger: true,
                                                    onSelect: () => setDisconnecting(a.id),
                                                },
                                            ]}
                                        />
                                    )}
                                </td>
                            </tr>
                        ))}
                    </Table>
                </PageSection>
                <PageSection
                    title="Connect an agent"
                    lead={
                        mcp
                            ? 'Add this URL to an agent as an MCP server. It asks for your consent here.'
                            : 'Agents are turned off on this instance. Connected apps work again once an admin turns them back on.'
                    }
                >
                    {mcp && (
                        <div className="max-w-xl">
                            <CopyValue label="MCP server URL" value={mcp} />
                        </div>
                    )}
                </PageSection>
            </PageBody>
        </AppShell>
    );
}
