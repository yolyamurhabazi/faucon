<?php

namespace App\Services\Discovery;

use App\Models\Blog;
use App\Models\Job;
use App\Models\ProfessionalProject;
use App\Models\ResearchRecord;
use App\Models\Startup;
use App\Models\Webinar;
use App\Services\Professional\ProfessionalAccessService;
use App\User;
use Illuminate\Support\Facades\Cache;

class PublicDiscoveryHomeService
{
    public function __construct(private ProfessionalAccessService $access)
    {
    }

    public function sections(?User $user): array
    {
        $cacheKey = 'public_discovery_home:'.app()->getLocale().':'.($user?->id ?? 'guest');

        return Cache::remember($cacheKey, $user ? 60 : 300, fn () => $this->buildSections($user));
    }

    private function buildSections(?User $user): array
    {
        $blocked = $user ? $this->access->blockedUserIds((int) $user->id) : [];
        $sections = [];

        if ($user) {
            $courses = \App\Models\Sale::query()->where('buyer_id', $user->id)->whereNotNull('webinar_id')
                ->with(['webinar.translations', 'webinar.teacher'])->latest('created_at')->limit(4)->get()->pluck('webinar')
                ->filter(fn ($course) => $course && $course->status === Webinar::$active && !$course->private)->unique('id');
            if ($courses->isNotEmpty()) {
                $sections[] = $this->section('continue', trans('discovery.continue_learning'), 'play-circle', $courses->map(fn ($course) => $this->courseCard($course))->values()->all());
            }
        }

        $featured = Webinar::query()->where('status', Webinar::$active)->where('private', false)->where('only_for_students', false)
            ->when($blocked, fn ($q) => $q->whereNotIn('teacher_id', $blocked))->with(['translations', 'teacher'])->latest()->limit(4)->get()
            ->map(fn ($course) => $this->courseCard($course))->all();
        if ($featured) $sections[] = $this->section('featured', trans('discovery.featured'), 'star-1', $featured);

        if (!empty(getJobsGeneralSettings('status'))) {
            $jobsQuery = Job::query()->where('status', 'publish')->when($blocked, fn ($q) => $q->whereNotIn('creator_id', $blocked))->with('translations');
            if ($user && ($skillIds = $user->professionalSkills()->pluck('skills.id'))->isNotEmpty()) {
                $jobsQuery->withCount(['professionalSkills as matching_skills_count' => fn ($q) => $q->whereIn('skills.id', $skillIds)])->orderByDesc('matching_skills_count');
            }
            $jobs = $jobsQuery->latest('created_at')->limit(4)->get()->map(fn ($job) => $this->card('job', $job->title, $job->getUrl(), $job->summary, null, 'briefcase'))->all();
            if ($jobs) $sections[] = $this->section('jobs', trans('discovery.jobs_for_you'), 'briefcase', $jobs);
        }

        if (!empty(getFeaturesSettings('research_repository'))) {
            $records = ResearchRecord::query()->publicCatalog()->when($blocked, fn ($q) => $q->whereNotIn('owner_id', $blocked))->with('translations')
                ->latest('published_at')->limit(4)->get()->map(fn ($record) => $this->card('research', $record->title, $record->canonical_url, $record->abstract, null, 'archive-book'))->all();
            if ($records) $sections[] = $this->section('research', trans('discovery.new_research'), 'archive-book', $records);
        }

        $projects = ProfessionalProject::query()->where('status', 'published')->where('visibility', 'public')->when($blocked, fn ($q) => $q->whereNotIn('owner_id', $blocked))
            ->latest()->limit(3)->get()->map(fn ($project) => $this->card('project', $project->title, '/projects/'.$project->slug, $project->summary, $project->cover_image, 'folder-open'));
        $startups = Startup::query()->where('status', 'published')->when($blocked, fn ($q) => $q->whereNotIn('owner_id', $blocked))
            ->latest()->limit(3)->get()->map(fn ($startup) => $this->card('startup', $startup->name, '/startups/'.$startup->slug, $startup->tagline, $startup->logo, 'building-4'));
        $work = $projects->concat($startups)->take(6)->values()->all();
        if ($work) $sections[] = $this->section('ecosystem', trans('discovery.ecosystem_spotlight'), 'category-2', $work);

        $articles = Blog::query()->where('status', 'publish')->when($blocked, fn ($q) => $q->whereNotIn('author_id', $blocked))->with('translations')
            ->latest('created_at')->limit(4)->get()->map(fn ($post) => $this->card('article', $post->title, $post->getUrl(), $post->subtitle, $post->image, 'note-2'))->all();
        if ($articles) $sections[] = $this->section('community', trans('discovery.latest_articles'), 'note-2', $articles);

        return $sections;
    }

    private function courseCard(Webinar $course): array
    {
        return $this->card('course', $course->title, $course->getUrl(), $course->teacher?->full_name, $course->getImage(), 'book-1');
    }

    private function card(string $type, string $title, string $url, ?string $description, ?string $image, string $icon): array
    {
        return compact('type', 'title', 'url', 'description', 'image', 'icon');
    }

    private function section(string $key, string $title, string $icon, array $items): array
    {
        return compact('key', 'title', 'icon', 'items');
    }
}
