import { router } from '@inertiajs/react';
import { useState } from 'react';
import { Button } from '@/components/ui/button';
import { CentredShell } from '@/layouts/CentredShell';

type Props = Consent | { refused: string };

interface Consent {
    app: { name: string; logo: string | null; host: string | null };
    redirectHost: string;
    /** Whether the answer goes to an app on this computer. */
    local: boolean;
    request: Record<string, string>;
}

export default function Authorize(props: Props) {
    if ('refused' in props) {
        return (
            <CentredShell title="Can't Connect App">
                <p role="alert" className="text-danger">
                    {props.refused}
                </p>
            </CentredShell>
        );
    }
    return <AskConsent {...props} />;
}

function AskConsent({ app, redirectHost, local, request }: Consent) {
    const [processing, setProcessing] = useState(false);
    const answer = (approve: boolean) => {
        if (processing) return;
        setProcessing(true);
        router.post('/oauth/authorize', { request, approve }, { onFinish: () => setProcessing(false) });
    };
    return (
        <CentredShell
            title={`Connect ${app.name}`}
            lead="It will read and change work items as you, in every workspace you're in."
        >
            <dl className="flex flex-col gap-2 border border-line p-3 wrap-break-word">
                <div className="flex items-center gap-2 font-semibold">
                    {app.logo && <img src={app.logo} alt="" className="size-6" />}
                    {app.name}
                </div>
                <div>
                    <dt className="text-mute">Published by</dt>
                    <dd>{app.host ?? 'Unverified: the app registered itself'}</dd>
                </div>
                <div>
                    <dt className="text-mute">Returns to</dt>
                    <dd>{local ? `${redirectHost}, an app on this computer` : redirectHost}</dd>
                </div>
            </dl>
            <p className="text-mute">
                Only connect apps you trust. You can disconnect it from your account at any time.
            </p>
            <div className="flex gap-2">
                <Button variant="primary" disabled={processing} onClick={() => answer(true)}>
                    Allow
                </Button>
                <Button disabled={processing} onClick={() => answer(false)}>
                    Deny
                </Button>
            </div>
        </CentredShell>
    );
}
