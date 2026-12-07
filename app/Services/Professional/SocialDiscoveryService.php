<?php

namespace App\Services\Professional;

use App\Models\Blog;
use App\Models\Job;
use App\Models\ProfessionalProject;
use App\Models\ResearchRecord;
use App\Models\Startup;
use App\User;
use Illuminate\Support\Collection;

class SocialDiscoveryService
{
    public function __construct(private ProfessionalAccessService $access) {}

    /**
     * Build lightweight, visibility-safe discovery modules to interleave with
     * the social feed. The ordering is pseudo-random but stable for a given
     * cursor so refreshes do not make the page jump.
     */
    public function modules(?User $viewer, string $seed, int $limit = 2): Collection
    {
        $blocked = $viewer ? $this->access->blockedUserIds($viewer->id) : [];

        return collect([
            'jobs' => fn () => $this->jobs($seed),
            'startups' => fn () => $this->startups($seed, $blocked),
            'projects' => fn () => $this->projects($seed, $blocked),
            'research' => fn () => $this->research($seed, $blocked),
            'news' => fn () => $this->news($seed, $blocked),
        ])->sortBy(fn ($factory, $type) => sprintf('%u', crc32($seed.'|'.$type)))
            ->map(fn ($factory) => $factory())
            ->filter(fn ($module) => !empty($module['items']) && count($module['items']) >= 2)
            ->take(max(0, $limit))
            ->values();
    }

    private function jobs(string $seed): array
    {
        $items = Job::query()->where('status', 'publish')->where('private', false)
            ->where(fn ($query) => $query->whereNull('hiring_end_date')->orWhere('hiring_end_date', '>', time()))
            ->with(['creator', 'employmentType'])->latest('created_at')->limit(12)->get()
            ->map(fn (Job $job) => [
                'title' => $job->title,
                'summary' => $job->summary ?: optional($job->creator)->full_name,
                'meta' => collect([$job->work_arrangement ? trans('social.'.$job->work_arrangement) : null, $job->currency])->filter()->join(' · '),
                'url' => $job->getUrl(),
            ]);

        return $this->module('jobs', 'briefcase', trans('social.discovery_jobs'), trans('social.discovery_jobs_hint'), url('/jobs'), $items, $seed);
    }

    private function startups(string $seed, array $blocked): array
    {
        $items = Startup::query()->where('status', 'published')
            ->when($blocked, fn ($query) => $query->whereNotIn('owner_id', $blocked))
            ->withCount(['members', 'projects', 'jobs'])->latest()->limit(12)->get()
            ->map(fn (Startup $startup) => [
                'title' => $startup->name,
                'summary' => $startup->tagline ?: $startup->pitch,
                'meta' => collect([$startup->sector, $startup->stage, $startup->country])->filter()->join(' · '),
                'url' => url('/startups/'.$startup->slug),
            ]);

        return $this->module('startups', 'building-4', trans('social.discovery_startups'), trans('social.discovery_startups_hint'), url('/startups'), $items, $seed);
    }

    private function projects(string $seed, array $blocked): array
    {
        $items = ProfessionalProject::query()->where('status', 'published')->where('visibility', 'public')
            ->when($blocked, fn ($query) => $query->whereNotIn('owner_id', $blocked))
            ->with(['owner', 'skills.translations'])->withCount(['comments', 'reactions'])->latest()->limit(12)->get()
            ->map(fn (ProfessionalProject $project) => [
                'title' => $project->title,
                'summary' => $project->summary,
                'meta' => collect([
                    optional($project->owner)->full_name,
                    $project->looking_for_collaborators ? trans('social.collaborators_wanted') : null,
                ])->filter()->join(' · '),
                'url' => url('/projects/'.$project->slug),
            ]);

        return $this->module('projects', 'folder-open', trans('social.discovery_projects'), trans('social.discovery_projects_hint'), url('/projects'), $items, $seed);
    }

    private function research(string $seed, array $blocked): array
    {
        $items = ResearchRecord::query()->publicCatalog()
            ->when($blocked, fn ($query) => $query->whereNotIn('owner_id', $blocked))
            ->with(['owner', 'subjects.translations'])->latest('published_at')->limit(12)->get()
            ->map(fn (ResearchRecord $record) => [
                'title' => $record->title,
                'summary' => $record->abstract,
                'meta' => collect([trans('research.type_'.$record->type), optional($record->publication_date)->format('Y')])->filter()->join(' · '),
                'url' => $record->canonical_url,
            ]);

        return $this->module('research', 'archive-book', trans('social.discovery_research'), trans('social.discovery_research_hint'), url('/research'), $items, $seed);
    }

    private function news(string $seed, array $blocked): array
    {
        $items = Blog::query()->where('status', 'publish')
            ->when($blocked, fn ($query) => $query->whereNotIn('author_id', $blocked))
            ->with(['author', 'category'])->orderByDesc('created_at')->limit(12)->get()
            ->map(fn (Blog $post) => [
                'title' => $post->title,
                'summary' => $post->subtitle ?: strip_tags((string) $post->description),
                'meta' => collect([optional($post->category)->title, optional($post->author)->full_name])->filter()->join(' · '),
                'url' => url($post->getUrl()),
            ]);

        return $this->module('news', 'document', trans('social.discovery_news'), trans('social.discovery_news_hint'), url('/blog'), $items, $seed);
    }

    private function module(string $type, string $icon, string $title, string $hint, string $url, Collection $items, string $seed): array
    {
        if ($items->isNotEmpty()) {
            $offset = abs(crc32($seed.'|'.$type.'|items')) % $items->count();
            $items = $items->slice($offset)->concat($items->slice(0, $offset));
        }

        return compact('type', 'icon', 'title', 'hint', 'url') + ['items' => $items->take(3)->values()->all()];
    }
}
