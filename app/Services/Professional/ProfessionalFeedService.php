<?php

namespace App\Services\Professional;

use App\Models\ProfessionalPost;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Models\Startup;
use App\User;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Support\Facades\DB;

class ProfessionalFeedService
{
    public function __construct(private ProfessionalAccessService $access) {}

    public function query(?User $viewer, string $tab = 'for_you', bool $videosOnly = false, array $filters = []): Builder
    {
        $viewerId = $viewer?->id;
        $query = ProfessionalPost::query()->select('professional_posts.*')->with([
                'author.professionalProfile', 'publisher', 'media', 'hashtags', 'skills.translations', 'pollOptions',
                'repostOf.author.professionalProfile', 'repostOf.media',
                'comments' => fn ($q) => $q->whereNull('parent_id')->where('status', 'published')->latest()
                    ->withCount('reactions')->with([
                        'user.professionalProfile',
                        'reactions' => fn ($reaction) => $reaction->when($viewerId, fn ($mine) => $mine->where('user_id', $viewerId), fn ($none) => $none->whereRaw('1 = 0')),
                        'replies' => fn ($r) => $r->where('status', 'published')->oldest()->withCount('reactions')->with([
                            'user.professionalProfile',
                            'reactions' => fn ($reaction) => $reaction->when($viewerId, fn ($mine) => $mine->where('user_id', $viewerId), fn ($none) => $none->whereRaw('1 = 0')),
                        ]),
                    ]),
            ]);

        if ($tab === 'drafts') {
            $query->when($viewer, fn ($drafts) => $drafts->where('author_id', $viewer->id)->where('lifecycle_status', 'draft'), fn ($drafts) => $drafts->whereRaw('1 = 0'));
        } else {
            $query->where('professional_posts.status', 'published')
                ->where('professional_posts.lifecycle_status', 'published')
                ->where(fn ($q) => $q->whereNull('published_at')->orWhere('published_at', '<=', now()));
            $this->applyVisibility($query, $viewer);
        }

        if ($videosOnly) {
            $query->whereHas('media', fn ($q) => $q->where('type', 'video')->where('status', 'ready'));
        }

        if (!empty($filters['tag'])) {
            $query->whereHas('hashtags', fn ($hashtag) => $hashtag->where('slug', $filters['tag']));
        }
        if (!empty($filters['skill'])) {
            $query->whereHas('skills', fn ($skill) => $skill->where('public_id', $filters['skill'])->orWhere('slug', $filters['skill']));
        }
        if ($search = trim((string) ($filters['search'] ?? ''))) {
            $like = '%' . str_replace(['\\', '%', '_'], ['\\\\', '\\%', '\\_'], $search) . '%';
            $query->where(function (Builder $text) use ($like) {
                $text->where('professional_posts.body', 'like', $like)
                    ->orWhereHas('author', fn (Builder $author) => $author
                        ->where('full_name', 'like', $like)
                        ->orWhere('username', 'like', $like)
                        ->orWhereHas('professionalProfile', fn (Builder $profile) => $profile
                            ->where('professional_title', 'like', $like)
                            ->orWhere('summary', 'like', $like)))
                    ->orWhereHas('hashtags', fn (Builder $hashtag) => $hashtag
                        ->where('label', 'like', $like)
                        ->orWhere('slug', 'like', $like))
                    ->orWhereHas('skills', fn (Builder $skill) => $skill
                        ->where('skills.synonyms', 'like', $like)
                        ->orWhereHas('translations', fn (Builder $translation) => $translation
                            ->where('title', 'like', $like)
                            ->orWhere('description', 'like', $like)));
            });
        }

        if ($viewer) {
            $postType = (new ProfessionalPost())->getMorphClass();
            $query->addSelect([
                'skill_match' => DB::table('professional_post_skills')->selectRaw('COUNT(*)')
                    ->join('user_skills', 'user_skills.skill_id', '=', 'professional_post_skills.skill_id')
                    ->whereColumn('professional_post_skills.post_id', 'professional_posts.id')
                    ->where('user_skills.user_id', $viewer->id),
                'viewer_reaction' => DB::table('professional_reactions')->select('type')
                    ->whereColumn('reactable_id', 'professional_posts.id')->where('reactable_type', $postType)
                    ->where('user_id', $viewer->id)->limit(1),
                'viewer_bookmarked' => DB::table('professional_bookmarks')->selectRaw('1')
                    ->whereColumn('bookmarkable_id', 'professional_posts.id')->where('bookmarkable_type', $postType)
                    ->where('user_id', $viewer->id)->limit(1),
                'viewer_following_author' => DB::table('professional_follows')->selectRaw('1')
                    ->join('professional_profiles', 'professional_profiles.id', '=', 'professional_follows.followable_id')
                    ->where('professional_follows.followable_type', (new ProfessionalProfile())->getMorphClass())
                    ->whereColumn('professional_profiles.user_id', 'professional_posts.author_id')
                    ->where('professional_follows.user_id', $viewer->id)->limit(1),
                'viewer_preference' => DB::table('professional_feed_preferences')->select('preference')
                    ->whereColumn('post_id', 'professional_posts.id')->where('user_id', $viewer->id)->limit(1),
                'interest_skill_match' => DB::table('professional_post_skills as candidate_skills')->selectRaw('COUNT(DISTINCT candidate_skills.skill_id)')
                    ->join('professional_post_skills as preferred_skills', 'preferred_skills.skill_id', '=', 'candidate_skills.skill_id')
                    ->join('professional_feed_preferences as feed_preferences', 'feed_preferences.post_id', '=', 'preferred_skills.post_id')
                    ->whereColumn('candidate_skills.post_id', 'professional_posts.id')
                    ->where('feed_preferences.user_id', $viewer->id)->where('feed_preferences.preference', 'interested'),
                'interest_tag_match' => DB::table('professional_post_hashtags as candidate_tags')->selectRaw('COUNT(DISTINCT candidate_tags.hashtag_id)')
                    ->join('professional_post_hashtags as preferred_tags', 'preferred_tags.hashtag_id', '=', 'candidate_tags.hashtag_id')
                    ->join('professional_feed_preferences as feed_preferences', 'feed_preferences.post_id', '=', 'preferred_tags.post_id')
                    ->whereColumn('candidate_tags.post_id', 'professional_posts.id')
                    ->where('feed_preferences.user_id', $viewer->id)->where('feed_preferences.preference', 'interested'),
            ]);

            $query->whereNotExists(fn ($hidden) => $hidden->selectRaw('1')->from('professional_feed_preferences')
                ->whereColumn('professional_feed_preferences.post_id', 'professional_posts.id')
                ->where('professional_feed_preferences.user_id', $viewer->id)
                ->whereIn('professional_feed_preferences.preference', ['hidden', 'not_interested']));
        }

        if ($tab === 'following' && !$viewer) {
            $query->whereRaw('1 = 0');
        } elseif ($tab === 'following' && $viewer) {
            $follows = DB::table('professional_follows')->where('user_id', $viewer->id);
            $followedUsers = (clone $follows)
                ->where('followable_type', (new User())->getMorphClass())->pluck('followable_id');
            $followedProfileIds = (clone $follows)->where('followable_type', (new ProfessionalProfile())->getMorphClass())->pluck('followable_id');
            $followedUsers = $followedUsers->merge(ProfessionalProfile::query()->whereIn('id', $followedProfileIds)->pluck('user_id'));
            $followedStartups = (clone $follows)->where('followable_type', (new Startup())->getMorphClass())->pluck('followable_id');
            $followedProjects = (clone $follows)->where('followable_type', (new ProfessionalProject())->getMorphClass())->pluck('followable_id');
            $connected = $this->connectedUserIds($viewer->id);
            $authorIds = $followedUsers->merge($connected)->push($viewer->id)->unique();
            $query->where(function ($followed) use ($authorIds, $followedStartups, $followedProjects) {
                $followed->whereIn('author_id', $authorIds)
                    ->orWhere(fn ($q) => $q->where('publisher_type', (new Startup())->getMorphClass())->whereIn('publisher_id', $followedStartups))
                    ->orWhere(fn ($q) => $q->where('publisher_type', (new ProfessionalProject())->getMorphClass())->whereIn('publisher_id', $followedProjects));
            });
        }

        return match ($tab) {
            'drafts' => $query->latest('updated_at')->latest('id'),
            'latest' => $query->latest('published_at')->latest('id'),
            'following' => $query->latest('last_activity_at')->latest('id'),
            default => $query->selectRaw('(reactions_count * 3 + comments_count * 4 + shares_count * 5 + CASE WHEN views_count > 1000 THEN 50 ELSE views_count / 20 END) AS feed_score')
                ->when($viewer, fn ($ranked) => $ranked->orderByDesc('interest_skill_match')->orderByDesc('interest_tag_match')->orderByDesc('skill_match'))->orderByDesc('feed_score')
                ->latest('last_activity_at')->latest('id'),
        };
    }

    public function canView(?User $viewer, ProfessionalPost $post): bool
    {
        if ($post->status !== 'published' || $post->lifecycle_status !== 'published') return $viewer?->id === $post->author_id;
        if ($viewer && $this->access->usersAreBlocked($viewer->id, $post->author_id)) return false;
        if ($post->visibility === 'public') return true;
        if (!$viewer) return false;
        if ($viewer->id === $post->author_id) return true;
        if ($post->visibility === 'connections') return in_array($post->author_id, $this->connectedUserIds($viewer->id), true);
        if ($post->visibility === 'members') return $this->isPublisherMember($viewer->id, $post);
        return false;
    }

    public function connectedUserIds(int $userId): array
    {
        return DB::table('professional_connections')->where('status', 'accepted')
            ->where(fn ($q) => $q->where('requester_id', $userId)->orWhere('addressee_id', $userId))
            ->get()->map(fn ($row) => (int) ((int) $row->requester_id === $userId ? $row->addressee_id : $row->requester_id))
            ->unique()->values()->all();
    }

    private function applyVisibility(Builder $query, ?User $viewer): void
    {
        if (!$viewer) { $query->where('visibility', 'public'); return; }
        $blocked = $this->access->blockedUserIds($viewer->id);
        if ($blocked) $query->whereNotIn('author_id', $blocked);
        $connected = $this->connectedUserIds($viewer->id);
        $query->where(function ($visibility) use ($viewer, $connected) {
            $visibility->where('visibility', 'public')->orWhere('author_id', $viewer->id)
                ->orWhere(fn ($q) => $q->where('visibility', 'connections')->whereIn('author_id', $connected))
                ->orWhere(function ($q) use ($viewer) {
                    $q->where('visibility', 'members')->where(function ($members) use ($viewer) {
                        $members->where(fn ($startup) => $startup->where('publisher_type', (new Startup())->getMorphClass())
                            ->whereExists(fn ($sub) => $sub->selectRaw('1')->from('startup_members')->whereColumn('startup_members.startup_id', 'professional_posts.publisher_id')->where('startup_members.user_id', $viewer->id)->where('startup_members.status', 'active')))
                            ->orWhere(fn ($project) => $project->where('publisher_type', (new ProfessionalProject())->getMorphClass())
                                ->whereExists(fn ($sub) => $sub->selectRaw('1')->from('project_members')->whereColumn('project_members.project_id', 'professional_posts.publisher_id')->where('project_members.user_id', $viewer->id)->where('project_members.status', 'active')));
                    });
                });
        });
    }

    private function isPublisherMember(int $userId, ProfessionalPost $post): bool
    {
        if ($post->publisher_type === (new Startup())->getMorphClass()) return DB::table('startup_members')->where('startup_id', $post->publisher_id)->where('user_id', $userId)->where('status', 'active')->exists();
        if ($post->publisher_type === (new ProfessionalProject())->getMorphClass()) return DB::table('project_members')->where('project_id', $post->publisher_id)->where('user_id', $userId)->where('status', 'active')->exists();
        return false;
    }
}
