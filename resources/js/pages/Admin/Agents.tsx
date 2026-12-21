import { useForm } from '@inertiajs/react';
import { CopyValue } from '@/components/CopyValue';
import { PageBody, PageSection } from '@/components/PageBody';
import { ReadOnly } from '@/components/ReadOnly';
import { adminSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Switch } from '@/components/ui/switch';
import { AppShell } from '@/layouts/AppShell';

interface AgentsSwitch {
    enabled: boolean;
    /** The environment variable that sets it, if one does. */
    locked: string;
    mcp: string;
}

export default function Agents({ agents }: { agents: AgentsSwitch }) {
    const form = useForm({ enabled: agents.enabled });
    const locked = agents.locked !== '';
    return (
        <AppShell section={adminSection} actions={locked && <ReadOnly why="Set by the environment" />}>
            <PageBody>
                <PageSection lead="Agents connect through MCP and act as the person who lets them in, with that person's roles. Each person connects theirs under Account → Connected Apps.">
                    <form
                        className="flex md:max-w-sm flex-col gap-3"
                        onSubmit={(e) => {
                            e.preventDefault();
                            if (form.processing || locked) return;
                            form.put('/admin/agents', { preserveScroll: true, onSuccess: () => form.setDefaults() });
                        }}
                    >
                        <Switch
                            label="Agents"
                            hint={
                                locked ? (
                                    <>
                                        Set by <code className="font-mono">{agents.locked}</code>
                                    </>
                                ) : (
                                    'Off stops every connected agent at once, and keeps their connections for when it’s back on.'
                                )
                            }
                            disabled={locked}
                            checked={form.data.enabled}
                            onChange={(on) => form.setData('enabled', on)}
                        />
                        {agents.enabled && (
                            <CopyValue caption="MCP server URL" label="MCP server URL" value={agents.mcp} />
                        )}
                        <div>
                            <Button
                                type="submit"
                                variant="primary"
                                disabled={locked || form.processing || !form.isDirty}
                            >
                                Save
                            </Button>
                        </div>
                    </form>
                </PageSection>
            </PageBody>
        </AppShell>
    );
}
