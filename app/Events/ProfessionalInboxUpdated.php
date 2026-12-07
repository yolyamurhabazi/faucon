<?php

namespace App\Events;

use Illuminate\Broadcasting\PrivateChannel;
use Illuminate\Contracts\Broadcasting\ShouldBroadcast;
use Illuminate\Foundation\Events\Dispatchable;
use Illuminate\Queue\SerializesModels;

class ProfessionalInboxUpdated implements ShouldBroadcast
{
    use Dispatchable, SerializesModels;

    public function __construct(public string $username, public string $conversationPublicId) {}

    public function broadcastOn(): array
    {
        return [new PrivateChannel('professional-inbox.'.$this->username)];
    }

    public function broadcastAs(): string
    {
        return 'professional.inbox.updated';
    }

    public function broadcastWith(): array
    {
        return ['conversationPublicId' => $this->conversationPublicId];
    }
}
