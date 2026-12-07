<?php

namespace App\Services\Professional;

use App\Models\ProfessionalProject;
use App\Models\Skill;
use App\Models\Startup;
use App\User;
use Illuminate\Http\Request;

class SocialHomeFeedService
{
    public function __construct(
        private ProfessionalFeedService $feed,
        private ProfessionalStoryService $stories,
        private SocialDiscoveryService $discovery
    ) {
    }

    public function data(Request $request): array
    {
        $validated = validator($request->query(), [
            'tab' => 'nullable|in:for_you,following,latest,videos,drafts',
            'tag' => 'nullable|string|max:100',
            'skill' => 'nullable|string|max:100',
            'search' => 'nullable|string|max:200',
        ])->validate();

        $tab = $validated['tab'] ?? 'for_you';
        $viewer = auth('web')->user();
        $videosOnly = $tab === 'videos';

        abort_if($videosOnly && empty(getFeaturesSettings('social_video')), 404);

        $posts = $this->feed
            ->query(
                $viewer,
                $videosOnly ? 'latest' : $tab,
                $videosOnly,
                ['tag' => $validated['tag'] ?? null, 'skill' => $validated['skill'] ?? null, 'search' => $validated['search'] ?? null]
            )
            ->cursorPaginate($videosOnly ? 8 : 10)
            ->withQueryString();

        $feedSeed = implode('|', [
            $tab,
            (string) $request->query('cursor', 'first'),
            (string) auth('web')->id(),
            app()->getLocale(),
        ]);

        return [
            'posts' => $posts,
            'tab' => $tab,
            'videosOnly' => $videosOnly,
            'publisherOptions' => $this->publisherOptions($viewer),
            'skills' => Skill::query()->where('active', true)->with('translations')->orderBy('slug')->limit(100)->get(),
            'stories' => $this->stories->active($viewer)->limit(24)->get(),
            'discoveryBlocks' => $this->discovery->modules($viewer, $feedSeed, 3),
            'feedSeed' => $feedSeed,
        ];
    }

    private function publisherOptions(?User $user): array
    {
        if (!$user) {
            return [];
        }

        $startups = Startup::query()
            ->where(fn ($query) => $query
                ->where('owner_id', $user->id)
                ->orWhereHas('members', fn ($members) => $members
                    ->where('users.id', $user->id)
                    ->where('startup_members.status', 'active')))
            ->orderBy('name')
            ->get()
            ->map(fn ($item) => ['type' => 'startup', 'public_id' => $item->public_id, 'label' => $item->name]);

        $projects = ProfessionalProject::query()
            ->where(fn ($query) => $query
                ->where('owner_id', $user->id)
                ->orWhereHas('members', fn ($members) => $members
                    ->where('users.id', $user->id)
                    ->where('project_members.status', 'active')))
            ->orderBy('title')
            ->get()
            ->map(fn ($item) => ['type' => 'project', 'public_id' => $item->public_id, 'label' => $item->title]);

        return $startups->concat($projects)->values()->all();
    }
}
