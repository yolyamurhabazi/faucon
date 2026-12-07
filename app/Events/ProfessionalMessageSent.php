<?php

namespace App\Events;

use Illuminate\Broadcasting\PrivateChannel;
use Illuminate\Contracts\Broadcasting\ShouldBroadcast;
use Illuminate\Foundation\Events\Dispatchable;
use Illuminate\Queue\SerializesModels;

class ProfessionalMessageSent implements ShouldBroadcast
{
    use Dispatchable, SerializesModels;

    public function __construct(public string $conversationPublicId, public array $message) {}
    public function broadcastOn(): array { return [new PrivateChannel('professional-conversation.'.$this->conversationPublicId)]; }
    public function broadcastAs(): string { return 'professional.message.sent'; }
    public function broadcastWith(): array { return ['conversationPublicId' => $this->conversationPublicId, 'message' => $this->message]; }
}
