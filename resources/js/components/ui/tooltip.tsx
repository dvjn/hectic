import { Tooltip, TooltipContent, TooltipTrigger } from '@ui-sdk/react/tooltip';
import type { ReactElement, ReactNode } from 'react';
import { fade } from './styles';

export function Tip({ content, children }: { content: ReactNode; children: ReactElement }) {
    return (
        <Tooltip delay={400}>
            <TooltipTrigger render={children} />
            <TooltipContent className={`z-50 border border-line bg-fg px-2 py-1 text-meta text-bg ${fade}`}>
                {content}
            </TooltipContent>
        </Tooltip>
    );
}
