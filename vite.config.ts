import inertia from '@inertiajs/vite';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import laravel from 'laravel-vite-plugin';
import { defineConfig, lazyPlugins } from 'vite-plus';

const publicOrigin = process.env.VITE_PUBLIC_ORIGIN ? new URL(process.env.VITE_PUBLIC_ORIGIN) : undefined;

export default defineConfig(({ isSsrBuild }) => ({
    lint: {
        ignorePatterns: ['public/**', 'bootstrap/ssr/**', 'storage/**'],
        options: { denyWarnings: true, typeAware: true, typeCheck: true },
    },
    fmt: {
        printWidth: 120,
        tabWidth: 4,
        singleQuote: true,
        ignorePatterns: ['**/*.md', 'resources/views/**', 'engine/icons.json'],
    },
    plugins: lazyPlugins(() => [
        laravel({
            input: 'resources/js/app.tsx',
            refresh: false,
            detectTls: false,
        }),
        inertia(),
        react(),
        tailwindcss(),
    ]),
    ssr: isSsrBuild ? { noExternal: true } : undefined,
    server: {
        host: publicOrigin ? '0.0.0.0' : 'localhost',
        ...(publicOrigin && {
            origin: publicOrigin.origin,
            allowedHosts: [publicOrigin.hostname],
            cors: { origin: process.env.APP_URL },
            hmr: {
                host: publicOrigin.hostname,
                protocol: publicOrigin.protocol === 'https:' ? 'wss' : 'ws',
                clientPort: Number(publicOrigin.port) || (publicOrigin.protocol === 'https:' ? 443 : 80),
            },
        }),
        watch: { ignored: ['**/storage/**'] },
    },
}));
