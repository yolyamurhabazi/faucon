<?php

namespace App\Jobs;

use App\Services\Email\PublicationAnnouncementService;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Foundation\Bus\Dispatchable;

class SendPublicationAnnouncement
{
    use Dispatchable;

    public function __construct(public string $modelClass, public int $modelId)
    {
    }

    public function handle(PublicationAnnouncementService $announcements): void
    {
        if (!is_subclass_of($this->modelClass, Model::class)) {
            return;
        }

        $content = $this->modelClass::query()->find($this->modelId);
        if ($content) {
            $announcements->announce($content);
        }
    }
}
