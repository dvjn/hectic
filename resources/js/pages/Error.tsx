interface Props {
    error: {
        status: number;
        message: string;
    };
}

export default function Error({ error }: Props) {
    return (
        <main className="flex min-h-screen items-center justify-center gap-4 p-6">
            <span className="border-r border-current/15 pr-4 text-lg font-medium">{error.status}</span>
            <p className="text-sm opacity-70">{error.message}</p>
        </main>
    );
}
