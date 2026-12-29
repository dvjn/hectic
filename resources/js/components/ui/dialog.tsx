import {
    AlertDialog,
    AlertDialogBackdrop,
    AlertDialogClose,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogTitle,
    AlertDialogTrigger,
} from '@ui-sdk/react/alert-dialog';
import { Dialog, DialogBackdrop, DialogClose, DialogContent, DialogTitle } from '@ui-sdk/react/dialog';
import { useRef, useState, type ReactElement, type ReactNode } from 'react';
import { buttonClass, Kbd } from './button';
import { TextInput } from './field';
import { buttonRing, fade } from './styles';

const firstField = 'input, textarea, [role=combobox], button';
const head = 'flex h-bar flex-none items-center justify-between border-b border-line px-4';
const backdrop = `fixed inset-0 z-40 bg-black/45 ${fade}`;
const content = `fixed inset-x-4 top-1/8 z-50 mx-auto flex max-h-3/4 max-w-140 flex-col canvas border border-line text-fg shadow-dialog ${fade}`;

/** A work item done over the page: creation forms and transition forms. */
export function Modal({
    open,
    onOpenChange,
    title,
    children,
}: {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    title: ReactNode;
    children: ReactNode;
}) {
    const body = useRef<HTMLDivElement>(null);
    return (
        <Dialog open={open} onOpenChange={(next) => onOpenChange(next)}>
            <DialogBackdrop className={backdrop} />
            <DialogContent
                className={content}
                initialFocus={() =>
                    body.current?.querySelector<HTMLElement>('[data-autofocus]') ??
                    body.current?.querySelector<HTMLElement>(firstField)
                }
            >
                <header className={head}>
                    <DialogTitle className="font-semibold">{title}</DialogTitle>
                    <DialogClose className={`cursor-pointer text-mute hover:text-fg ${buttonRing}`} aria-label="Close">
                        <Kbd>Esc</Kbd>
                    </DialogClose>
                </header>
                <div ref={body} className="flex flex-col gap-4 overflow-y-auto p-4">
                    {children}
                </div>
            </DialogContent>
        </Dialog>
    );
}

/** Asks before something that can't be undone; with `typeToConfirm`, the person types it first. */
export function ConfirmDialog({
    trigger,
    open,
    onOpenChange,
    title,
    description,
    confirmLabel,
    typeToConfirm,
    onConfirm,
}: {
    trigger?: ReactElement;
    open?: boolean;
    onOpenChange?: (open: boolean) => void;
    title: string;
    description: ReactNode;
    confirmLabel: string;
    typeToConfirm?: string;
    onConfirm: () => void;
}) {
    const [typed, setTyped] = useState('');
    return (
        <AlertDialog
            open={open}
            onOpenChange={(next, details) => {
                if (!next && details.returnValue === 'confirm') onConfirm();
                if (!next) setTyped('');
                onOpenChange?.(next);
            }}
        >
            {trigger && <AlertDialogTrigger render={trigger} />}
            <AlertDialogBackdrop className={backdrop} />
            <AlertDialogContent className={content}>
                <header className={head}>
                    <AlertDialogTitle className="font-semibold">{title}</AlertDialogTitle>
                    <AlertDialogClose
                        className={`cursor-pointer text-mute hover:text-fg ${buttonRing}`}
                        aria-label="Close"
                    >
                        <Kbd>Esc</Kbd>
                    </AlertDialogClose>
                </header>
                <div className="flex flex-col gap-3 p-4">
                    <AlertDialogDescription className="text-mute">{description}</AlertDialogDescription>
                    {typeToConfirm && (
                        <TextInput
                            aria-label={`Type ${typeToConfirm} to confirm`}
                            placeholder={typeToConfirm}
                            value={typed}
                            onChange={(e) => setTyped(e.target.value)}
                        />
                    )}
                    <div className="flex justify-end gap-2">
                        <AlertDialogClose className={buttonClass('secondary')}>Cancel</AlertDialogClose>
                        <AlertDialogClose
                            value="confirm"
                            disabled={typeToConfirm !== undefined && typed !== typeToConfirm}
                            className={buttonClass('danger')}
                        >
                            {confirmLabel}
                        </AlertDialogClose>
                    </div>
                </div>
            </AlertDialogContent>
        </AlertDialog>
    );
}
