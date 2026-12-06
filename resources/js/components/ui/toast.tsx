import { X } from 'lucide-react';
import { Toast, ToastClose, ToastDescription, ToastRegion, ToastTitle } from '@ui-sdk/react/toast';
import { fade } from './styles';

export { toast } from '@ui-sdk/react/toast';

/** Where messages appear: refusals from the server, and what just happened. */
export function Toaster() {
    return (
        <ToastRegion className="fixed right-4 bottom-10 left-4 z-50 ml-auto flex max-w-96 flex-col gap-2">
            {() => (
                <Toast
                    className={`flex items-start gap-3 border border-line bg-bg px-3 py-2.5 shadow-popup data-[type=error]:border-danger ${fade}`}
                >
                    <div className="flex flex-1 flex-col gap-0.5">
                        <ToastTitle className="font-semibold" />
                        <ToastDescription className="text-mute" />
                    </div>
                    <ToastClose aria-label="Dismiss" className="cursor-pointer text-mute hover:text-fg">
                        <X size={14} aria-hidden="true" />
                    </ToastClose>
                </Toast>
            )}
        </ToastRegion>
    );
}
