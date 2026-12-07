<?php

namespace App\Services\Professional;

use App\Events\SocialStreamUpdated;
use App\Models\ProfessionalSocialEvent;
use Illuminate\Database\Eloquent\Model;

class SocialEventService
{
    public function record(string $type, ?Model $subject, ?int $actorId, string $visibility, array $payload = []): ProfessionalSocialEvent
    {
        $event = ProfessionalSocialEvent::query()->create([
            'event_type' => $type, 'actor_id' => $actorId, 'subject_type' => $subject?->getMorphClass(),
            'subject_id' => $subject?->getKey(), 'visibility' => $visibility, 'payload' => $payload,
        ]);
        // Only public metadata may travel through the public WebSocket channel.
        // Connection/member/private events remain available through the
        // authorization-aware incremental polling endpoint.
        if ($visibility === 'public' && !empty(getFeaturesSettings('social_realtime'))) {
            broadcast(new SocialStreamUpdated($event))->toOthers();
        }
        return $event;
    }
}
