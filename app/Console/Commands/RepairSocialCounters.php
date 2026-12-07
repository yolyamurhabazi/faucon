<?php

namespace App\Console\Commands;

use App\Models\ProfessionalPost;
use Illuminate\Console\Command;

class RepairSocialCounters extends Command
{
    protected $signature = 'social:repair-counters {--post=}';
    protected $description = 'Recalculate materialized social counters from their source tables';

    public function handle(): int
    {
        $query = ProfessionalPost::withTrashed();
        if ($this->option('post')) $query->where('public_id', $this->option('post'));
        $processed = 0;
        $query->orderBy('id')->chunkById(200, function ($posts) use (&$processed) {
            foreach ($posts as $post) {
                $post->updateQuietly([
                    'reactions_count' => $post->reactions()->count(),
                    'comments_count' => $post->comments()->where('status', 'published')->count(),
                    'views_count' => $post->impressions()->count(),
                    'shares_count' => $post->shares()->count(),
                ]);
                $processed++;
            }
        });
        $this->info("Repaired {$processed} social post counter set(s).");
        return self::SUCCESS;
    }
}
