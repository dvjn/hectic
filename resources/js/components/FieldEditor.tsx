import { Check } from 'lucide-react';

import { useEffect, useRef, useState } from 'react';

import { FieldInput, toInput } from '@/components/FieldInput';

import type { Field, Json, WorkItem } from '@/types';

// Text, number and list fields save when focus leaves them, or on Enter for a
// one-line field; the rest save on change. A refused value goes back to the saved
// one, with the reason under it.
export function FieldEditor({
    field,
    item,
    save,
}: {
    field: Field;
    item: WorkItem;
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
                // In the control's right end, over its arrow or icon, inside the focus ring.
                <span
                    role="status"
                    className="pointer-events-none absolute top-0.5 right-0.5 flex h-7 items-center bg-bg px-1.75 text-accent-text"
                >
                    <Check size={14} aria-hidden="true" />
                    <span className="sr-only">Saved</span>
                </span>
            )}
            <FieldInput
                field={field}
                value={deferred ? value : stored}
                onChange={(v) => (deferred ? setValue(v) : send(v))}
            />
        </div>
    );
}
