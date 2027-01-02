/** Tells someone who can't change the page who can. */
export function ReadOnly({ editors }: { editors: string }) {
    return <span className="px-2 text-mute">Read only · {editors} edit</span>;
}
