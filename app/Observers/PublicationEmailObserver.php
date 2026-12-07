<?php

namespace App\Observers;

use App\Jobs\SendPublicationAnnouncement;
use App\Models\Job;
use App\Models\ProfessionalProject;
use App\Models\ResearchRecord;
use App\Models\Startup;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Facades\DB;

class PublicationEmailObserver
{
    public function created(Model $content): void
    {
        if ($this->discoverable($content)) {
            $this->schedule($content);
        }
    }

    public function updated(Model $content): void
    {
        if ($this->discoverable($content) && !$this->originallyDiscoverable($content)) {
            $this->schedule($content);
        }
    }

    private function schedule(Model $content): void
    {
        if (!config('mail.discovery_enabled')) {
            return;
        }

        $class = get_class($content);
        $id = $content->getKey();
        DB::connection($content->getConnectionName())->afterCommit(
            fn () => SendPublicationAnnouncement::dispatchAfterResponse($class, $id)
        );
    }

    private function discoverable(Model $content): bool
    {
        return match (true) {
            $content instanceof Job => $content->status === 'publish' && !$content->private,
            $content instanceof ProfessionalProject => $content->status === 'published' && $content->visibility === 'public',
            $content instanceof Startup => $content->status === 'published',
            $content instanceof ResearchRecord => $content->status === 'published' && !empty($content->published_at),
            default => false,
        };
    }

    private function originallyDiscoverable(Model $content): bool
    {
        return match (true) {
            $content instanceof Job => $content->getOriginal('status') === 'publish' && !$content->getOriginal('private'),
            $content instanceof ProfessionalProject => $content->getOriginal('status') === 'published' && $content->getOriginal('visibility') === 'public',
            $content instanceof Startup => $content->getOriginal('status') === 'published',
            $content instanceof ResearchRecord => $content->getOriginal('status') === 'published' && !empty($content->getOriginal('published_at')),
            default => false,
        };
    }
}
