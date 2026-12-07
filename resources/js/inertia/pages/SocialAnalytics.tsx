import { FormEvent, useState } from 'react';
import { Head, Link, router } from '@inertiajs/react';
import { Icon } from '../components/Icon';
import type { AnalyticsLabels, AnalyticsPost, FrontendPageProps } from '../types';

interface SocialAnalyticsProps extends FrontendPageProps {
    filters: { from: string; to: string };
    totals: Record<string, number>;
    retention: Record<string, number>;
    sources: Array<{ source: string; total: number }>;
    posts: {
        data: AnalyticsPost[];
        currentPage: number;
        lastPage: number;
        previousUrl: string | null;
        nextUrl: string | null;
        total: number;
    };
    labels: AnalyticsLabels;
}

const metricDefinitions: Array<{ key: string; label: keyof AnalyticsLabels; icon: 'chart' | 'eye' | 'video' | 'timer'; suffix?: string }> = [
    { key: 'posts', label: 'posts', icon: 'chart' },
    { key: 'impressions', label: 'impressions', icon: 'eye' },
    { key: 'unique_reach', label: 'uniqueReach', icon: 'eye' },
    { key: 'video_views', label: 'videoViews', icon: 'video' },
    { key: 'watch_seconds', label: 'watchTime', icon: 'timer', suffix: 's' },
    { key: 'average_watch_seconds', label: 'averageWatchTime', icon: 'timer', suffix: 's' },
    { key: 'completion_rate', label: 'completionRate', icon: 'video', suffix: '%' },
    { key: 'engagement_rate', label: 'engagementRate', icon: 'chart', suffix: '%' },
];

export default function SocialAnalytics({ filters, totals, retention, sources, posts, labels, locale, direction }: SocialAnalyticsProps) {
    const [from, setFrom] = useState(filters.from);
    const [to, setTo] = useState(filters.to);
    const formatter = new Intl.NumberFormat(locale, { maximumFractionDigits: 1 });

    const submit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        router.get(window.location.pathname, { from, to }, {
            preserveScroll: true,
            preserveState: true,
            replace: true,
            only: ['filters', 'totals', 'retention', 'sources', 'posts'],
        });
    };

    return (
        <section className="analytics-pilot" dir={direction} aria-labelledby="analytics-title">
            <Head title={labels.title} />

            <header className="analytics-pilot__header">
                <div>
                    <h1 id="analytics-title" className="font-24 font-weight-bold">{labels.title}</h1>
                    <p className="font-13 text-gray-500 mt-4">{labels.period}</p>
                </div>
                <form className="analytics-pilot__filters" onSubmit={submit}>
                    <label>
                        <span>{labels.from}</span>
                        <input className="form-control" type="date" value={from} max={to} onChange={(event) => setFrom(event.target.value)} />
                    </label>
                    <label>
                        <span>{labels.to}</span>
                        <input className="form-control" type="date" value={to} min={from} onChange={(event) => setTo(event.target.value)} />
                    </label>
                    <button className="btn btn-primary" type="submit">{labels.apply}</button>
                </form>
            </header>

            <div className="analytics-pilot__metrics" role="list">
                {metricDefinitions.map((metric) => (
                    <article className="analytics-pilot__metric bg-white rounded-16" role="listitem" key={metric.key}>
                        <span className="analytics-pilot__metric-icon"><Icon name={metric.icon} width="22" height="22" /></span>
                        <div>
                            <div className="font-12 text-gray-500">{labels[metric.label]}</div>
                            <strong className="font-24">{formatter.format(totals[metric.key] ?? 0)}{metric.suffix}</strong>
                        </div>
                    </article>
                ))}
            </div>

            <div className="analytics-pilot__split">
                <article className="bg-white rounded-16 p-20">
                    <h2 className="font-16">{labels.retention}</h2>
                    {Object.entries(retention).map(([milestone, rate]) => (
                        <div className="analytics-pilot__retention" key={milestone}>
                            <div><span>{milestone}%</span><strong>{formatter.format(rate)}%</strong></div>
                            <progress max="100" value={Math.min(100, rate)} aria-label={`${labels.retention} ${milestone}%`} />
                        </div>
                    ))}
                </article>
                <article className="bg-white rounded-16 p-20">
                    <h2 className="font-16">{labels.sources}</h2>
                    {sources.length > 0 ? sources.map((source) => (
                        <div className="analytics-pilot__source" key={source.source}>
                            <span>{source.source}</span><strong>{formatter.format(source.total)}</strong>
                        </div>
                    )) : <p className="text-gray-500 mt-16">{labels.noAnalytics}</p>}
                </article>
            </div>

            <div className="analytics-pilot__table bg-white rounded-16">
                <div className="table-responsive">
                    <table className="table">
                        <thead><tr><th>{labels.publication}</th><th>{labels.impressions}</th><th>{labels.videoViews}</th><th>{labels.watchTime}</th><th>{labels.reactions}</th><th>{labels.comments}</th><th>{labels.shares}</th></tr></thead>
                        <tbody>
                            {posts.data.map((post) => (
                                <tr key={post.publicId}>
                                    <td><a href={post.url}>{post.excerpt}</a></td>
                                    <td>{formatter.format(post.impressions)}</td>
                                    <td>{formatter.format(post.videoViews)}</td>
                                    <td>{formatter.format(post.watchSeconds)}s</td>
                                    <td>{formatter.format(post.reactions)}</td>
                                    <td>{formatter.format(post.comments)}</td>
                                    <td>{formatter.format(post.shares)}</td>
                                </tr>
                            ))}
                            {posts.data.length === 0 && <tr><td colSpan={7} className="text-center text-gray-500 py-32">{labels.noAnalytics}</td></tr>}
                        </tbody>
                    </table>
                </div>
                {(posts.previousUrl || posts.nextUrl) && (
                    <nav className="analytics-pilot__pagination" aria-label={labels.publication}>
                        {posts.previousUrl ? <Link className="btn btn-sm btn-outline-primary" href={posts.previousUrl} preserveScroll>{'‹'}</Link> : <span />}
                        <span>{posts.currentPage} / {posts.lastPage}</span>
                        {posts.nextUrl ? <Link className="btn btn-sm btn-outline-primary" href={posts.nextUrl} preserveScroll>{'›'}</Link> : <span />}
                    </nav>
                )}
            </div>
        </section>
    );
}
