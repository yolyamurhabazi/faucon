<?php

namespace App\Services\Professional;

use App\Models\ProfessionalPost;
use App\Models\ProfessionalPostMedia;
use App\Models\ProfessionalComment;
use App\User;

class SocialPostPresenter
{
    public function present(ProfessionalPost $post, bool $detailed = false): array
    {
        $post->loadMissing([
            'author.professionalProfile', 'publisher', 'media', 'hashtags', 'skills.translations', 'pollOptions',
            'repostOf.author.professionalProfile', 'repostOf.media',
        ]);

        $payload = [
            'public_id' => $post->public_id,
            'type' => $post->post_type,
            'body' => $post->body,
            'language' => $post->language,
            'visibility' => $post->visibility,
            'comments_enabled' => (bool) $post->comments_enabled,
            'lifecycle_status' => $post->lifecycle_status,
            'media_status' => $post->media_status,
            'published_at' => optional($post->published_at ?: $post->created_at)->toIso8601String(),
            'edited_at' => optional($post->edited_at)->toIso8601String(),
            'url' => url('/network/posts/'.$post->public_id),
            'author' => $this->user($post->author),
            'publisher' => $post->publisher ? [
                'type' => class_basename($post->publisher_type),
                'public_id' => $post->publisher->public_id ?? null,
                'name' => $post->publisher->name ?? $post->publisher->title ?? null,
            ] : null,
            'hashtags' => $post->hashtags->map(fn ($tag) => ['slug' => $tag->slug, 'label' => $tag->label])->values(),
            'skills' => $post->skills->map(fn ($skill) => ['public_id' => $skill->public_id, 'slug' => $skill->slug, 'title' => $skill->title])->values(),
            'media' => $post->media->map(fn (ProfessionalPostMedia $media) => $this->media($media))->values(),
            'poll' => $post->post_type === 'poll' ? $post->pollOptions->map(fn ($option) => [
                'public_id' => $option->public_id,
                'label' => $option->label,
                'votes_count' => (int) $option->votes_count,
            ])->values() : null,
            'counts' => [
                'reactions' => (int) $post->reactions_count,
                'comments' => (int) $post->comments_count,
                'views' => (int) $post->views_count,
                'shares' => (int) $post->shares_count,
            ],
            'viewer' => [
                'reaction' => $post->viewer_reaction ?? null,
                'bookmarked' => (bool) ($post->viewer_bookmarked ?? false),
                'owner' => auth('web')->check() && (int) auth('web')->id() === (int) $post->author_id,
                'following_author' => (bool) ($post->viewer_following_author ?? false),
                'preference' => $post->viewer_preference ?? null,
            ],
        ];

        if ($post->repostOf) {
            $payload['repost_of'] = [
                'public_id' => $post->repostOf->public_id,
                'body' => $post->repostOf->body,
                'author' => $this->user($post->repostOf->author),
                'url' => url('/network/posts/'.$post->repostOf->public_id),
            ];
        }

        if ($detailed) {
            $post->loadMissing(['comments' => fn ($query) => $query->whereNull('parent_id')->where('status', 'published')->latest()->with(['user.professionalProfile', 'replies.user.professionalProfile'])]);
            $payload['comments'] = $post->comments->map(fn (ProfessionalComment $comment) => $this->presentComment($comment))->values();
        }

        return $payload;
    }

    public function presentComment(ProfessionalComment $comment): array
    {
        $comment->loadMissing(['user.professionalProfile']);

        return [
            'public_id' => $comment->public_id,
            'body' => $comment->body,
            'gif_url' => $comment->gif_url,
            'reactions_count' => (int) ($comment->reactions_count ?? $comment->reactions()->count()),
            'viewer_reaction' => $comment->relationLoaded('reactions') ? optional($comment->reactions->first())->type : null,
            'owner' => auth('web')->check() && (int) auth('web')->id() === (int) $comment->user_id,
            'author' => $this->user($comment->user),
            'created_at' => optional($comment->created_at)->toIso8601String(),
            'replies' => $comment->relationLoaded('replies')
                ? $comment->replies->map(fn (ProfessionalComment $reply) => $this->presentComment($reply))->values()
                : [],
        ];
    }

    private function media(ProfessionalPostMedia $media): array
    {
        $base = url('/network/media/'.$media->public_id);

        return [
            'public_id' => $media->public_id,
            'type' => $media->type,
            'mime_type' => $media->mime_type,
            'original_name' => $media->original_name,
            'size_bytes' => (int) $media->size_bytes,
            'duration_seconds' => $media->duration_seconds,
            'width' => $media->width,
            'height' => $media->height,
            'orientation' => $media->orientation,
            'status' => $media->status,
            'alt_text' => $media->alt_text,
            'caption' => $media->caption,
            'original_url' => $media->type === 'link' ? null : $base.'/original',
            'external_url' => $media->type === 'link' ? $media->url : null,
            'poster_url' => $media->poster_path ? $base.'/poster.jpg' : null,
            'hls_url' => $media->hls_path ? $base.'/master.m3u8' : null,
        ];
    }

    private function user(?User $user): ?array
    {
        if (!$user) return null;
        $profile = $user->relationLoaded('professionalProfile') ? $user->professionalProfile : $user->professionalProfile()->first();

        return [
            'name' => $user->full_name,
            'username' => $user->username,
            'headline' => $user->headline,
            'avatar' => url($user->getAvatar()),
            'portfolio_url' => $profile && $profile->is_public ? $profile->public_url : null,
            'profile_public_id' => $profile?->public_id,
        ];
    }
}
