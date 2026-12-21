import type { ReactNode } from 'react';

/**
 * Rows under hairlines, with muted column names; `empty` shows when there are no
 * rows. A table wider than its section scrolls sideways inside it.
 */
export function Table({ head, empty, children }: { head: string[]; empty?: string; children: ReactNode }) {
    return (
        <div className="overflow-x-auto">
            <table className="w-full border-collapse">
                <thead>
                    <tr className="h-control border-b border-line text-left text-mute">
                        {head.map((h, i) => (
                            <th key={h || i} scope="col" className="pr-4 font-normal">
                                {h}
                            </th>
                        ))}
                    </tr>
                </thead>
                <tbody>
                    {children}
                    {empty && (
                        <tr>
                            <td colSpan={head.length} className="h-control text-mute">
                                {empty}
                            </td>
                        </tr>
                    )}
                </tbody>
            </table>
        </div>
    );
}

export const row = 'h-control border-b border-line';

export function Person({ name, handle }: { name: string; handle: string }) {
    return (
        <span className="whitespace-nowrap">
            {name} <span className="text-meta text-mute">@{handle}</span>
        </span>
    );
}
