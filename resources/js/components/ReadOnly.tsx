/** Tells someone who can't change the page who can, or why nobody can here. */
export function ReadOnly({ editors, why }: { editors?: string; why?: string }) {
    return <span className="px-2 text-mute">Read only · {why ?? `${editors} edit`}</span>;
}
