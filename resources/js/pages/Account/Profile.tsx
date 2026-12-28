import { Link, useForm, usePage } from '@inertiajs/react';
import { PageBody } from '@/components/PageBody';
import { accountSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { focusRing } from '@/components/ui/styles';
import { toast } from '@/components/ui/toast';
import { AppShell } from '@/layouts/AppShell';

interface Props {
    account: { name: string; handle: string; email: string };
}

type Renamed = {
    old: string;
    projects: { workspace: string; slug: string; key: string; name: string; maintains: boolean }[];
};

export default function Profile({ account }: Props) {
    const form = useForm({ name: account.name, handle: account.handle });
    const { renamed } = usePage().flash as { renamed?: Renamed };
    return (
        <AppShell section={accountSection}>
            <PageBody>
                <form
                    className="flex md:max-w-sm flex-col gap-3"
                    onSubmit={(e) => {
                        e.preventDefault();
                        if (form.processing) return;
                        form.patch('/account', {
                            onSuccess: () => {
                                form.setDefaults();
                                toast.success('Profile saved');
                            },
                        });
                    }}
                >
                    <Field label="Email">
                        <TextInput value={account.email} readOnly />
                    </Field>
                    <Field label="Name" error={form.errors.name}>
                        <TextInput
                            autoComplete="name"
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                        />
                    </Field>
                    <Field label="Handle" error={form.errors.handle}>
                        <TextInput
                            value={form.data.handle}
                            onChange={(e) => form.setData('handle', e.target.value.toLowerCase())}
                        />
                    </Field>
                    <Button
                        type="submit"
                        variant="primary"
                        disabled={form.processing || !form.isDirty}
                        className="self-start"
                    >
                        Save
                    </Button>
                </form>
                {renamed && (
                    <div role="status" className="flex md:max-w-sm flex-col gap-2 border border-accent p-3">
                        <span>
                            These project configs still name <span className="font-semibold">{renamed.old}</span>, so
                            they no longer find you. Change it to{' '}
                            <span className="font-semibold">{account.handle}</span> in each:
                        </span>
                        <ul className="flex flex-col gap-1">
                            {renamed.projects.map((p) => (
                                <li key={`${p.slug}/${p.key}`}>
                                    {p.maintains ? (
                                        <Link
                                            href={`/w/${p.slug}/${p.key}/config`}
                                            className={`text-accent-text hover:underline ${focusRing}`}
                                        >
                                            {p.workspace} / {p.name}
                                        </Link>
                                    ) : (
                                        <span>
                                            {p.workspace} / {p.name}{' '}
                                            <span className="text-mute">(ask a maintainer)</span>
                                        </span>
                                    )}
                                </li>
                            ))}
                        </ul>
                    </div>
                )}
            </PageBody>
        </AppShell>
    );
}
