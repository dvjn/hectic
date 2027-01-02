import { useForm } from '@inertiajs/react';
import { useEffect, useMemo, useRef } from 'react';
import { projectSection } from '@/components/shell/sections';
import { AppShell } from '@/layouts/AppShell';
import { CodeEditor, type CodeEditorHandle } from '@/components/CodeEditor';
import { mod } from '@/components/keys';
import { Button } from '@/components/ui/button';
import { focusRing } from '@/components/ui/styles';
import type { Schema, Shell } from '@/types';

interface Problem {
    line: number;
    path: string;
    message: string;
}

interface Props extends Shell {
    schema: Schema;
    source: string;
    version: number;
    broken: boolean;
    problems: Problem[];
}

export default function Edit({ schema, source, version, broken, problems, ...shell }: Props) {
    const url = `/w/${shell.workspace.slug}/${schema.key}/config`;
    const form = useForm({ source });
    const text = form.data.source;
    const editor = useRef<CodeEditorHandle>(null);
    const problemLines = useMemo(() => problems.map((p) => p.line), [problems]);
    const edited = text !== source;
    const changed = edited || problems.length > 0;

    useEffect(() => form.setData('source', source), [source]);

    const save = () => {
        if (!form.processing) form.put(url, { preserveScroll: true });
    };

    return (
        <AppShell section={projectSection(shell)} keys={[[`${mod} S`, 'save']]}>
            <div className="flex h-full flex-col">
                <div className="flex min-h-bar flex-none items-center gap-3 border-b border-line py-2 pr-2 pl-4 text-mute">
                    <span>Version {version}</span>
                    {broken ? (
                        <span className="text-danger">Version {version} doesn't load: fix it and save</span>
                    ) : problems.length > 0 ? (
                        <span className="text-danger">Not saved: version {version} stays in effect</span>
                    ) : (
                        edited && <span className="text-accent-text">Unsaved changes</span>
                    )}
                    <Button
                        variant="primary"
                        hint={`${mod} S`}
                        onClick={save}
                        disabled={form.processing || !changed}
                        className="ml-auto flex-none"
                    >
                        Save
                    </Button>
                </div>
                {problems.length > 0 && (
                    <ul className="flex max-h-48 flex-none flex-col overflow-auto border-b border-line">
                        {problems.map((p) => (
                            <li key={`${p.line}:${p.path}:${p.message}`}>
                                <button
                                    type="button"
                                    onClick={() => p.line && editor.current?.goTo(p.line)}
                                    className={`flex h-row w-full cursor-pointer items-center gap-3 px-4 text-left hover:bg-soft ${focusRing}`}
                                >
                                    <span className="w-20 flex-none text-danger">{p.line ? `line ${p.line}` : ''}</span>
                                    <span className="text-mute">{p.path}</span>
                                    <span>{p.message}</span>
                                </button>
                            </li>
                        ))}
                    </ul>
                )}
                <div className="min-h-0 flex-1">
                    <CodeEditor
                        ref={editor}
                        label="Configuration source"
                        value={text}
                        onChange={(v) => form.setData('source', v)}
                        onSave={save}
                        problemLines={problemLines}
                    />
                </div>
            </div>
        </AppShell>
    );
}
