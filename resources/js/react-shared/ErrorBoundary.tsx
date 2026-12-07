import { Component, type ErrorInfo, type ReactNode } from 'react';

interface Props { children: ReactNode; fallbackUrl?: string; }
interface State { failed: boolean; }

export class ErrorBoundary extends Component<Props, State> {
    state: State = { failed: false };
    static getDerivedStateFromError(): State { return { failed: true }; }
    componentDidCatch(error: Error, info: ErrorInfo) {
        console.error('React module failed', error, info.componentStack);
        window.dispatchEvent(new CustomEvent('react:module-error', { detail: { message: error.message } }));
    }
    render() {
        if (!this.state.failed) return this.props.children;
        const url = this.props.fallbackUrl ?? `${window.location.pathname}${window.location.search ? `${window.location.search}&react=0` : '?react=0'}`;
        return <div className="react-module-fallback bg-white rounded-16 p-24" role="alert"><strong>Cette interface n’a pas pu être chargée.</strong><p className="text-gray-500 mt-8">La version classique reste disponible sans perte de données.</p><a className="btn btn-primary mt-12" href={url}>Ouvrir la version classique</a></div>;
    }
}
