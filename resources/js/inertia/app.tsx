import { createInertiaApp } from '@inertiajs/react';
import { createRoot } from 'react-dom/client';
import { ErrorBoundary } from '../react-shared/ErrorBoundary';
import './pilot.css';

const pages = import.meta.glob('./pages/**/*.tsx');

createInertiaApp({
    resolve: async (name) => {
        const loader = pages[`./pages/${name}.tsx`];

        if (!loader) {
            throw new Error(`Unknown Inertia page: ${name}`);
        }

        const page = await loader() as { default: React.ComponentType };
        return page.default;
    },
    setup({ el, App, props }) {
        createRoot(el).render(<ErrorBoundary><App {...props} /></ErrorBoundary>);
    },
    progress: {
        color: 'var(--primary, #43d477)',
        showSpinner: false,
    },
});
