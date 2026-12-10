import { Check, Copy } from 'lucide-react';
import { useEffect, useState } from 'react';
import { IconButton } from '@/components/ui/button';

/** A value to take elsewhere, such as a DNS record or a one-time password, with a button that copies it. */
export function CopyValue({ caption, label, value }: { caption?: string; label: string; value: string }) {
    const [copied, setCopied] = useState(false);
    useEffect(() => {
        if (!copied) return;
        const timer = setTimeout(() => setCopied(false), 1500);
        return () => clearTimeout(timer);
    }, [copied]);
    const box = (
        <div className="flex h-control min-w-0 items-center gap-1 border border-line bg-soft pr-1 pl-2">
            <code className="min-w-0 flex-1 truncate font-mono select-all" title={value}>
                {value}
            </code>
            <IconButton
                label={copied ? `Copied ${label}` : `Copy ${label}`}
                onClick={() => void navigator.clipboard.writeText(value).then(() => setCopied(true))}
            >
                {copied ? <Check size={14} aria-hidden="true" /> : <Copy size={14} aria-hidden="true" />}
            </IconButton>
        </div>
    );
    if (!caption) return box;
    return (
        <div className="flex min-w-0 flex-col gap-1">
            <span className="text-mute">{caption}</span>
            {box}
        </div>
    );
}
