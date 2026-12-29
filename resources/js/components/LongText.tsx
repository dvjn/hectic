import { useState } from 'react';
import { mod } from './keys';
import { Button } from './ui/button';
import { focusRing } from './ui/styles';
import { TextArea } from './ui/field';

function readDraft(key: string): string | null {
    try {
        return localStorage.getItem(key);
    } catch {
        return null;
    }
}

function writeDraft(key: string, value: string | null) {
    try {
        if (value === null) localStorage.removeItem(key);
        else localStorage.setItem(key, value);
    } catch {
        // Storage can be unavailable (private windows, blocked site data); the draft is a convenience.
    }
}

/**
 * Long text shown as text, edited with an explicit Save or Cancel. Leaving the
 * editor never saves: unchanged, it closes; changed, it stays open, and the
 * unsent draft is kept in this browser until then.
 */
export function LongText({
    label,
    value,
    draftKey,
    onSave,
    placeholder,
}: {
    label: string;
    value: string;
    draftKey: string;
    onSave: (value: string, done: () => void, failed: () => void) => void;
    placeholder: string;
}) {
    const key = `draft:${draftKey}`;
    const [draft, setDraft] = useState<string | null>(() => readDraft(key));
    const [saving, setSaving] = useState(false);
    const [discarding, setDiscarding] = useState(false);
    const editing = draft !== null;
    const dirty = editing && draft !== value;

    const change = (v: string | null) => {
        setDraft(v);
        setDiscarding(false);
        writeDraft(key, v);
    };
    const save = () => {
        if (!dirty) return change(null);
        setSaving(true);
        onSave(
            draft,
            () => {
                setSaving(false);
                change(null);
            },
            () => setSaving(false),
        );
    };
    const cancel = () => {
        if (dirty && !discarding) return setDiscarding(true);
        change(null);
    };

    if (!editing) {
        return (
            <button
                type="button"
                aria-label={`Edit ${label}`}
                onClick={() => change(value)}
                className={`-mx-2.25 flex min-h-16 cursor-text self-stretch items-start border border-transparent px-2 py-1.5 text-left whitespace-pre-wrap hover:bg-soft ${focusRing} ${value ? '' : 'text-mute'}`}
            >
                <span>{value || placeholder}</span>
            </button>
        );
    }

    return (
        <div
            className="flex flex-col gap-2"
            onBlur={(e) => {
                if (!dirty && !e.currentTarget.contains(e.relatedTarget as Node | null)) change(null);
            }}
        >
            <TextArea
                data-autofocus
                autoFocus
                aria-label={label}
                className="min-h-40"
                value={draft}
                onFocus={(e) => e.currentTarget.setSelectionRange(draft.length, draft.length)}
                onChange={(e) => change(e.target.value)}
                onKeyDown={(e) => {
                    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
                        e.preventDefault();
                        save();
                    } else if (e.key === 'Escape') {
                        e.preventDefault();
                        cancel();
                    }
                }}
            />
            <div className="flex items-center gap-2">
                <Button variant="primary" hint={`${mod} ↵`} onClick={save} disabled={saving}>
                    Save
                </Button>
                <Button variant="ghost" onClick={cancel}>
                    Cancel
                </Button>
                {discarding && <span className="text-mute">Unsaved changes. Esc or Cancel again to discard.</span>}
            </div>
        </div>
    );
}
