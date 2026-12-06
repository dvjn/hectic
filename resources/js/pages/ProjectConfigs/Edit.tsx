import { router } from '@inertiajs/react';
import { useEffect, useMemo, useRef, useState } from 'react';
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
    const [text, setText] = useState(source);
    const [saving, setSaving] = useState(false);
    const editor = useRef<CodeEditorHandle>(null);
    const problemLines = useMemo(() => problems.map((p) => p.line), [problems]);
    const edited = text !== source;
    const changed = edited || problems.length > 0;

    useEffect(() => setText(source), [source]);

    const save = () => {
        if (saving) return;
        setSaving(true);
        router.put(url, { source: text }, { preserveScroll: true, onFinish: () => setSaving(false) });
    };

    return (
        <AppShell
            shell={shell}
            title="Configuration"
            actions={
                <Button variant="primary" hint={`${mod} S`} onClick={save} disabled={saving || !changed}>
                    Save
                </Button>
            }
            keys={[[`${mod} S`, 'save']]}
        >
            <div className="flex h-full flex-col">
                <div className="flex h-control flex-none items-center gap-3 border-b border-line px-4 text-mute">
                    <span>Version {version}</span>
                    {broken ? (
                        <span className="text-danger">Version {version} doesn't load: fix it and save</span>
                    ) : problems.length > 0 ? (
                        <span className="text-danger">Not saved: version {version} stays in effect</span>
                    ) : (
                        edited && <span className="text-accent-text">Unsaved changes</span>
                    )}
                </div>
                {problems.length > 0 && (
                    <ul className="flex max-h-48 flex-none flex-col overflow-auto border-b border-line">
                        {problems.map((p, i) => (
                            <li key={i}>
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
                        onChange={setText}
                        onSave={save}
                        problemLines={problemLines}
                    />
                </div>
            </div>
        </AppShell>
    );
}
