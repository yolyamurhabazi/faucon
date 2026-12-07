<?php

namespace App\Services\Discovery;

use App\Models\Blog;
use App\Models\Job;
use App\Models\ProfessionalProject;
use App\Models\Product;
use App\Models\ResearchRecord;
use App\Models\Startup;
use App\Models\Webinar;
use App\Services\Professional\ProfessionalAccessService;
use App\User;
use Illuminate\Support\Facades\Cache;

class PublicDiscoveryContextService
{
    public function __construct(private ProfessionalAccessService $access)
    {
    }

    public function rail(string $module, ?User $user = null): array
    {
        $locale = app()->getLocale();
        $cacheKey = 'public_discovery_rail:'.$locale.':'.$module.':'.($user?->id ?? 'guest');
        $ttl = $user ? 60 : 300;

        return Cache::remember($cacheKey, $ttl, fn () => $this->buildRail($module, $user));
    }

    private function buildRail(string $module, ?User $user): array
    {
        $blocked = $user ? $this->access->blockedUserIds((int) $user->id) : [];
        $blocks = [];

        if ($user) {
            $sales = \App\Models\Sale::query()->where('buyer_id', $user->id)->whereNotNull('webinar_id')
                ->with(['webinar.translations'])->latest('created_at')->limit(3)->get()
                ->filter(fn ($sale) => $sale->webinar && $sale->webinar->status === Webinar::$active && !$sale->webinar->private);
            if ($sales->isNotEmpty()) {
                $blocks[] = [
                    'title' => trans('discovery.continue_learning'),
                    'icon' => 'play-circle',
                    'items' => $sales->map(fn ($sale) => $this->card($sale->webinar->title, $sale->webinar->getUrl(), trans('discovery.resume_course'), $sale->webinar->getImage(), 'book-1'))->values()->all(),
                ];
            }
        }

        $contextBlock = match ($module) {
            'research' => $this->researchBlock($blocked),
            'ecosystem' => $this->ecosystemBlock($blocked),
            'store' => $this->storeBlock($blocked),
            'courses', 'people' => $this->coursesBlock($blocked),
            'community' => $this->communityBlock($blocked),
            default => $this->mixedBlock($blocked),
        };

        if (!empty($contextBlock['items'])) {
            $blocks[] = $contextBlock;
        }

        if ($module !== 'community') {
            $latest = $this->communityBlock($blocked);
            $latest['title'] = trans('discovery.latest_articles');
            if (!empty($latest['items'])) {
                $blocks[] = $latest;
            }
        }

        return $blocks;
    }

    private function researchBlock(array $blocked): array
    {
        $items = ResearchRecord::query()->publicCatalog()->when($blocked, fn ($q) => $q->whereNotIn('owner_id', $blocked))
            ->with('translations')->latest('published_at')->limit(4)->get()
            ->map(fn ($record) => $this->card($record->title, $record->canonical_url, trans('research.type_'.$record->type), null, 'archive-book'));

        return ['title' => trans('discovery.new_research'), 'icon' => 'archive-book', 'items' => $items->all()];
    }

    private function ecosystemBlock(array $blocked): array
    {
        $projects = ProfessionalProject::query()->where('status', 'published')->where('visibility', 'public')
            ->when($blocked, fn ($q) => $q->whereNotIn('owner_id', $blocked))->latest()->limit(2)->get()
            ->map(fn ($project) => $this->card($project->title, '/projects/'.$project->slug, trans('discovery.project'), $project->cover_image, 'folder-open'));
        $startups = Startup::query()->where('status', 'published')->when($blocked, fn ($q) => $q->whereNotIn('owner_id', $blocked))
            ->latest()->limit(2)->get()->map(fn ($startup) => $this->card($startup->name, '/startups/'.$startup->slug, $startup->sector ?: trans('discovery.startup'), $startup->logo, 'building-4'));

        return ['title' => trans('discovery.opportunities'), 'icon' => 'briefcase', 'items' => $projects->concat($startups)->values()->all()];
    }

    private function coursesBlock(array $blocked): array
    {
        $items = Webinar::query()->where('status', Webinar::$active)->where('private', false)->where('only_for_students', false)
            ->when($blocked, fn ($q) => $q->whereNotIn('teacher_id', $blocked))->with(['translations', 'teacher'])->latest()->limit(4)->get()
            ->map(fn ($course) => $this->card($course->title, $course->getUrl(), $course->teacher?->full_name ?: trans('discovery.course'), $course->getImage(), 'book-1'));

        return ['title' => trans('discovery.recommended_courses'), 'icon' => 'book-1', 'items' => $items->all()];
    }

    private function communityBlock(array $blocked): array
    {
        $items = Blog::query()->where('status', 'publish')->when($blocked, fn ($q) => $q->whereNotIn('author_id', $blocked))
            ->with(['translations', 'author'])->latest('created_at')->limit(4)->get()
            ->map(fn ($post) => $this->card($post->title, $post->getUrl(), $post->author?->full_name ?: trans('discovery.article'), $post->image, 'note-2'));

        return ['title' => trans('discovery.community_now'), 'icon' => 'messages', 'items' => $items->all()];
    }

    private function storeBlock(array $blocked): array
    {
        $items = Product::query()->where('status', Product::$active)->where('ordering', true)
            ->when($blocked, fn ($q) => $q->whereNotIn('creator_id', $blocked))
            ->with(['translations', 'creator', 'media', 'category.translations'])->latest('created_at')->limit(4)->get()
            ->map(fn ($product) => $this->card(
                $product->title,
                $product->getUrl(),
                $product->category?->title ?: trans('discovery.digital_book'),
                $product->thumbnail,
                'book'
            ));

        return ['title' => trans('discovery.recommended_books'), 'icon' => 'book', 'items' => $items->all()];
    }

    private function mixedBlock(array $blocked): array
    {
        $jobs = Job::query()->where('status', 'publish')->when($blocked, fn ($q) => $q->whereNotIn('creator_id', $blocked))
            ->with('translations')->latest('created_at')->limit(2)->get()
            ->map(fn ($job) => $this->card($job->title, $job->getUrl(), trans('discovery.job'), null, 'briefcase'));

        return ['title' => trans('discovery.for_you'), 'icon' => 'magic-star', 'items' => $jobs->concat(collect($this->researchBlock($blocked)['items'])->take(2))->values()->all()];
    }

    private function card(string $title, string $url, ?string $meta, ?string $image, string $icon): array
    {
        return compact('title', 'url', 'meta', 'image', 'icon');
    }
}
