import { attribute, labelOf, valueIcon } from '@/components/attributes';
import { Icon, Named } from '@/components/Icon';
import { fieldIcon, typeIcon } from '@/components/schema';

import type { CardEntry, CardLine, Schema, WorkItem } from '@/types';

/** The lines with a value to show, and the dividers between them. `says` are names left out. */
function filled(card: CardLine[], schema: Schema, item: WorkItem, says: string[]): CardLine[] {
    const out: CardLine[] = [];
    for (const line of card) {
        const held = line.filter((e) => !says.includes(e.name) && attribute(schema, item, e.name));
        if (held.length || (!line.length && out.at(-1)?.length)) out.push(held);
    }
    return out.at(-1)?.length === 0 ? out.slice(0, -1) : out;
}

/** What a config's card shows of a work item, on a board and in a preview. */
export function CardBody({
    schema,
    item,
    card,
    says = [],
}: {
    schema: Schema;
    item: WorkItem;
    card: CardLine[];
    says?: string[];
}) {
    return filled(card, schema, item, says).map((line, i) =>
        line.length ? (
            <span key={line[0].name} className="flex flex-wrap items-center gap-x-3 gap-y-1">
                {line.map((entry) => (
                    <CardValue key={entry.name} schema={schema} item={item} entry={entry} />
                ))}
            </span>
        ) : (
            <span key={i} aria-hidden="true" className="my-1 border-t border-line" />
        ),
    );
}

const looks: Record<string, string> = { title: 'font-semibold leading-snug', description: 'text-mute' };

function CardValue({ schema, item, entry }: { schema: Schema; item: WorkItem; entry: CardEntry }) {
    const { name, chip, lines, right } = entry;
    const own = name === 'type' ? typeIcon(schema, item.type) : valueIcon(schema, item, name);
    const value = attribute(schema, item, name);
    const side = right ? 'ml-auto' : '';
    if (!chip)
        return (
            <span className={`min-w-0 ${side} ${looks[name] ?? 'text-meta text-mute'}`}>
                <span
                    className={`wrap-anywhere ${lines ? 'line-clamp-(--lines)' : ''}`}
                    style={{ '--lines': lines } as React.CSSProperties}
                >
                    <Named icon={own}>{value}</Named>
                </span>
            </span>
        );
    return (
        <span className={`flex max-w-full min-w-0 items-center gap-1 border border-line px-1 text-meta ${side}`}>
            <Icon icon={entry.icon || (entry.label || !own ? fieldIcon(schema, name) : '')} className="text-mute" />
            {entry.label && <span className="flex-none text-mute">{labelOf(schema, name)}</span>}
            <Icon icon={own} className="text-mute" />
            <span className="truncate">{value}</span>
        </span>
    );
}
