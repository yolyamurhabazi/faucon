<?php

namespace App\Events;

use App\Models\ProfessionalSocialEvent;
use Illuminate\Broadcasting\Channel;
use Illuminate\Broadcasting\InteractsWithSockets;
use Illuminate\Contracts\Broadcasting\ShouldBroadcast;
use Illuminate\Foundation\Events\Dispatchable;
use Illuminate\Queue\SerializesModels;

class SocialStreamUpdated implements ShouldBroadcast
{
    use Dispatchable, InteractsWithSockets, SerializesModels;
    public string $queue = 'social-default';
    public function __construct(public ProfessionalSocialEvent $socialEvent) {}
    public function broadcastOn(): array { return [new Channel('professional-network.public')]; }
    public function broadcastAs(): string { return 'social.updated'; }
    public function broadcastWith(): array { return ['id' => $this->socialEvent->id, 'type' => $this->socialEvent->event_type, 'payload' => $this->socialEvent->payload, 'created_at' => $this->socialEvent->created_at?->toIso8601String()]; }
}
