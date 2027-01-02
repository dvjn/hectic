import { router, useForm, usePage } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';
import { Button, buttonClass } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { CentredShell } from '@/layouts/CentredShell';

interface Props {
    /** Whether the install has no accounts yet. */
    setup: boolean;
    /** The install's SSO, when it's all there is to sign in with, or ''. */
    sso: string;
    /** Whether anything on the install signs in with SSO: without, sign-in is one form. */
    steps: boolean;
    methods: Methods | null;
    /** Whether accounts may sign in with passwords; without, by a code sent by email. */
    passwords: boolean;
    /** Whether sign-in codes go out by email. */
    codes: boolean;
}

interface Methods {
    email: string;
    sso: SSO | null;
    step: 'options' | 'password' | 'code';
}

interface SSO {
    url: string;
}

export default function SignIn({ setup, sso, steps, methods, passwords, codes }: Props) {
    // Why a sign-in through SSO stopped, once it sent the person back here.
    const { sso_failed: stopped } = usePage().props.errors as Record<string, string | undefined>;
    const [email, setEmail] = useState('');
    const changeEmail = (from: string) => {
        setEmail(from);
        router.delete('/login/methods');
    };
    return (
        <CentredShell
            title={setup ? 'Create First Account' : 'Sign In'}
            lead={setup ? 'This account is the instance admin.' : undefined}
        >
            {stopped && (
                <p role="alert" className="text-danger">
                    {stopped}
                </p>
            )}
            {methods?.step === 'code' ? (
                <CodeStep
                    key={methods.email}
                    methods={methods}
                    passwords={passwords}
                    codes={codes}
                    onChange={() => changeEmail(methods.email)}
                />
            ) : sso ? (
                <a href={sso} className={buttonClass('primary')}>
                    Continue with SSO
                </a>
            ) : setup ? (
                <FirstAccount passwords={passwords} />
            ) : !steps && passwords ? (
                <PlainForm codes={codes} />
            ) : !methods ? (
                <EmailStep email={email} />
            ) : methods.step === 'options' && methods.sso ? (
                <OptionsStep
                    email={methods.email}
                    sso={methods.sso}
                    passwords={passwords}
                    codes={codes}
                    onChange={() => changeEmail(methods.email)}
                />
            ) : (
                <PasswordStep
                    key={methods.email}
                    methods={methods}
                    codes={codes}
                    onChange={() => changeEmail(methods.email)}
                />
            )}
        </CentredShell>
    );
}

function PlainForm({ codes }: { codes: boolean }) {
    const form = useForm({ email: '', password: '' });
    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing) form.post('/login', { onFinish: () => form.reset('password') });
            }}
        >
            <Field label="Email" error={form.errors.email}>
                <TextInput
                    type="email"
                    autoComplete="username"
                    autoFocus
                    value={form.data.email}
                    onChange={(e) => form.setData('email', e.target.value)}
                />
            </Field>
            <Field label="Password" error={form.errors.password}>
                <TextInput
                    type="password"
                    autoComplete="current-password"
                    value={form.data.password}
                    onChange={(e) => form.setData('password', e.target.value)}
                />
            </Field>
            <Button type="submit" variant="primary" disabled={form.processing}>
                Sign In
            </Button>
            {codes && <SendCode email={form.data.email} onError={(e) => form.setError('email', e)} />}
        </form>
    );
}

/** Emails a sign-in code to the email typed, and goes on to the step that takes it. */
function SendCode({
    email,
    onError,
    label = 'Email Me a Code',
}: {
    email: string;
    onError: (e: string) => void;
    label?: string;
}) {
    const [pending, setPending] = useState(false);
    return (
        <Button
            disabled={pending}
            onClick={() =>
                router.post(
                    '/login/code',
                    { email },
                    {
                        onStart: () => setPending(true),
                        onFinish: () => setPending(false),
                        onError: (e) => onError(e.email ?? Object.values(e).join(' ')),
                    },
                )
            }
        >
            {label}
        </Button>
    );
}

function EmailStep({ email }: { email: string }) {
    const form = useForm({ email });
    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing) form.post('/login/methods');
            }}
        >
            <Field label="Email" error={form.errors.email}>
                <TextInput
                    type="email"
                    autoComplete="username"
                    autoFocus
                    value={form.data.email}
                    onChange={(e) => form.setData('email', e.target.value)}
                />
            </Field>
            <Button type="submit" variant="primary" disabled={form.processing}>
                Continue
            </Button>
        </form>
    );
}

/** The email being signed in, as text, with the way back to the email step. */
function ChosenEmail({ email, onChange }: { email: string; onChange: () => void }) {
    return (
        <div className="flex items-center justify-between gap-2">
            <span className="min-w-0 truncate" title={email}>
                {email}
            </span>
            <Button variant="ghost" onClick={onChange}>
                Change
            </Button>
        </div>
    );
}

function OptionsStep({
    email,
    sso,
    passwords,
    codes,
    onChange,
}: {
    email: string;
    sso: SSO;
    passwords: boolean;
    codes: boolean;
    onChange: () => void;
}) {
    const link = useRef<HTMLAnchorElement>(null);
    useEffect(() => link.current?.focus(), []);
    const [pending, setPending] = useState(false);
    return (
        <div className="flex flex-col gap-3">
            <ChosenEmail email={email} onChange={onChange} />
            <a ref={link} href={sso.url} className={buttonClass('primary')}>
                Continue with SSO
            </a>
            {passwords && (
                <Button
                    disabled={pending}
                    onClick={() =>
                        router.post(
                            '/login/methods/password',
                            {},
                            { onStart: () => setPending(true), onFinish: () => setPending(false) },
                        )
                    }
                >
                    Use Password
                </Button>
            )}
            {codes && <SendCode email={email} onError={() => {}} />}
        </div>
    );
}

function PasswordStep({ methods, codes, onChange }: { methods: Methods; codes: boolean; onChange: () => void }) {
    const { email, sso } = methods;
    const form = useForm({ email, password: '' });
    // Set when the password was right but the workspace wants its SSO instead.
    const required = (form.errors as Record<string, string | undefined>).sso;
    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing) form.post('/login', { onFinish: () => form.reset('password') });
            }}
        >
            <ChosenEmail email={email} onChange={onChange} />
            <input type="email" name="email" autoComplete="username" value={email} readOnly hidden />
            <Field label="Password" error={form.errors.password ?? form.errors.email ?? required}>
                <TextInput
                    type="password"
                    autoComplete="current-password"
                    autoFocus
                    value={form.data.password}
                    onChange={(e) => form.setData('password', e.target.value)}
                />
            </Field>
            {required && sso && (
                <a href={sso.url} className={buttonClass('primary')}>
                    Continue with SSO
                </a>
            )}
            <Button type="submit" variant={required ? 'secondary' : 'primary'} disabled={form.processing}>
                Sign In
            </Button>
            {codes && !required && <SendCode email={email} onError={(e) => form.setError('password', e)} />}
            {!required && sso && (
                <a href={sso.url} className={buttonClass('secondary')}>
                    Use SSO
                </a>
            )}
        </form>
    );
}

function CodeStep({
    methods,
    passwords,
    codes,
    onChange,
}: {
    methods: Methods;
    passwords: boolean;
    codes: boolean;
    onChange: () => void;
}) {
    const { email, sso } = methods;
    const form = useForm({ email, code: '' });
    const errors = form.errors as Record<string, string | undefined>;
    // Set when the code was right but the workspace wants its SSO instead.
    const required = errors.sso;
    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing) form.post('/login', { onFinish: () => form.reset('code') });
            }}
        >
            <ChosenEmail email={email} onChange={onChange} />
            <Field
                label="Code"
                hint={codes ? 'Check your email for a 6-digit code.' : undefined}
                error={errors.code ?? errors.email ?? required}
            >
                <TextInput
                    autoComplete="one-time-code"
                    inputMode="numeric"
                    autoFocus
                    value={form.data.code}
                    onChange={(e) => form.setData('code', e.target.value)}
                />
            </Field>
            {required && sso && (
                <a href={sso.url} className={buttonClass('primary')}>
                    Continue with SSO
                </a>
            )}
            <Button type="submit" variant={required ? 'secondary' : 'primary'} disabled={form.processing}>
                Sign In
            </Button>
            {codes && <SendCode email={email} label="Send Another Code" onError={(e) => form.setError('code', e)} />}
            {passwords && !required && (
                <Button onClick={() => router.post('/login/methods/password')}>Use Password</Button>
            )}
        </form>
    );
}

function FirstAccount({ passwords }: { passwords: boolean }) {
    const form = useForm({ name: '', email: '', password: '', password_confirmation: '' });
    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing) form.post('/accounts');
            }}
        >
            <Field label="Name" error={form.errors.name}>
                <TextInput
                    autoComplete="name"
                    autoFocus
                    value={form.data.name}
                    onChange={(e) => form.setData('name', e.target.value)}
                />
            </Field>
            <Field label="Email" error={form.errors.email}>
                <TextInput
                    type="email"
                    autoComplete="username"
                    value={form.data.email}
                    onChange={(e) => form.setData('email', e.target.value)}
                />
            </Field>
            {passwords && (
                <>
                    <Field label="Password" hint="At least 8 characters." error={form.errors.password}>
                        <TextInput
                            type="password"
                            autoComplete="new-password"
                            value={form.data.password}
                            onChange={(e) => form.setData('password', e.target.value)}
                        />
                    </Field>
                    <Field label="Confirm password" error={form.errors.password_confirmation}>
                        <TextInput
                            type="password"
                            autoComplete="new-password"
                            value={form.data.password_confirmation}
                            onChange={(e) => form.setData('password_confirmation', e.target.value)}
                        />
                    </Field>
                </>
            )}
            <Button type="submit" variant="primary" disabled={form.processing}>
                Create Account
            </Button>
        </form>
    );
}
