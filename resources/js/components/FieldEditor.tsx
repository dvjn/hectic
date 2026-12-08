import { Check } from 'lucide-react';

import { useEffect, useRef, useState } from 'react';

import { FieldInput, toInput } from '@/components/FieldInput';

import type { Field, Json, WorkItem, UserRef } from '@/types';

// Text, number and list fields save when focus leaves them, or on Enter for a
// one-line field; the rest save on change. A refused value goes back to the saved
// one, with the reason under it.
export function FieldEditor({
    field,
    item,
    members,
    save,
}: {
    field: Field;
    item: WorkItem;
    members: UserRef[];
    save: (data: Record<string, Json>, done?: () => void, failed?: (e: Record<string, string>) => void) => void;
}) {
    const stored = item.fields[field.name];
    const [value, setValue] = useState<unknown>(stored);
    const [seen, setSeen] = useState<unknown>(stored);
    const [saved, setSaved] = useState(false);
    const cancelled = useRef(false);
    if (seen !== stored) {
        setSeen(stored);
        setValue(stored);
    }
    useEffect(() => {
        if (!saved) return;
        const t = setTimeout(() => setSaved(false), 1500);
        return () => clearTimeout(t);
    }, [saved]);
    const deferred = field.kind === 'text' || field.kind === 'number' || field.kind === 'list';
    const send = (v: unknown) =>
        save(
            { fields: { [field.name]: (deferred ? toInput(field, v) : v) as Json } },
            () => setSaved(true),
            () => setValue(stored),
        );
    return (
        <div
            className="relative"
            onBlur={(e) => {
                if (!deferred || e.currentTarget.contains(e.relatedTarget as Node | null)) return;
                if (cancelled.current) {
                    cancelled.current = false;
                    setValue(stored);
                } else if (value !== stored) send(value);
            }}
            onKeyDown={(e) => {
                if (!deferred || field.kind === 'list' || !(e.target instanceof HTMLInputElement)) return;
                if (e.key === 'Escape') cancelled.current = true;
                if (e.key === 'Enter' || e.key === 'Escape') e.target.blur();
            }}
        >
            {saved && (
                <span role="status" className="absolute right-0 -top-6 flex items-center gap-1 text-meta text-mute">
                    <Check size={12} aria-hidden="true" />
                    Saved
                </span>
            )}
            <FieldInput
                field={field}
                value={deferred ? value : stored}
                members={members}
                onChange={(v) => (deferred ? setValue(v) : send(v))}
            />
        </div>
    );
}
