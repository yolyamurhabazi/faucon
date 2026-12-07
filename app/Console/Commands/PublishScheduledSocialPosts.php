<?php

namespace App\Console\Commands;

use App\Models\ProfessionalPost;
use App\Services\Professional\SocialEventService;
use Illuminate\Console\Command;
use Illuminate\Support\Facades\DB;

class PublishScheduledSocialPosts extends Command
{
    protected $signature = 'social:publish-scheduled {--limit=200}';
    protected $description = 'Publish professional posts whose scheduled date has arrived';

    public function handle(SocialEventService $events): int
    {
        $count = 0;
        ProfessionalPost::query()->where('lifecycle_status', 'scheduled')->whereNotNull('scheduled_at')->where('scheduled_at', '<=', now())
            ->orderBy('scheduled_at')->limit(max(1, (int) $this->option('limit')))->get()->each(function (ProfessionalPost $post) use ($events, &$count) {
                $published = DB::transaction(function () use ($post) {
                    $locked = ProfessionalPost::query()->lockForUpdate()->find($post->id);
                    if (!$locked || $locked->lifecycle_status !== 'scheduled' || $locked->scheduled_at?->isFuture()) return null;
                    $locked->update(['lifecycle_status' => 'published', 'published_at' => now(), 'last_activity_at' => now()]);
                    return $locked;
                });
                if ($published) {
                    $events->record('PostPublished', $published, $published->author_id, $published->visibility, ['post_public_id' => $published->public_id]);
                    $count++;
                }
            });

        $this->info("Published {$count} scheduled social post(s).");
        return self::SUCCESS;
    }
}
