import { defineConfig } from 'vite';
import laravel from 'laravel-vite-plugin';
import react from '@vitejs/plugin-react';

export default defineConfig({
    plugins: [
        laravel({
            input: ['resources/js/inertia/app.tsx', 'resources/js/react-home/app.tsx', 'resources/js/messenger/app.ts'],
            refresh: false,
        }),
        react(),
    ],
    build: {
        sourcemap: false,
        target: 'es2020',
    },
});
