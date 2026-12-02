interface Props {
    oidcEnabled: boolean;
    signedInAs: string | null;
}

export default function Welcome({ oidcEnabled, signedInAs }: Props) {
    return (
        <main className="flex min-h-screen flex-col items-center justify-center gap-3 p-6">
            <h1 className="text-2xl font-semibold">Hectic</h1>
            {signedInAs && <p className="text-sm opacity-70">Signed in as {signedInAs}</p>}
            {oidcEnabled && (
                <a href="/auth/oidc" className="text-sm font-medium underline underline-offset-4">
                    {signedInAs ? 'Switch account' : 'Sign in with SSO'}
                </a>
            )}
        </main>
    );
}
