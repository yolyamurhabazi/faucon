<?php

namespace App\Events;

use Illuminate\Broadcasting\PrivateChannel;
use Illuminate\Contracts\Broadcasting\ShouldBroadcast;
use Illuminate\Foundation\Events\Dispatchable;
use Illuminate\Queue\SerializesModels;

class ProfessionalConversationRead implements ShouldBroadcast
{
    use Dispatchable, SerializesModels;

    public function __construct(public string $conversationPublicId, public int $userId) {}
    public function broadcastOn(): array { return [new PrivateChannel('professional-conversation.'.$this->conversationPublicId)]; }
    public function broadcastAs(): string { return 'professional.conversation.read'; }
    public function broadcastWith(): array { return ['conversationPublicId' => $this->conversationPublicId, 'userId' => $this->userId]; }
}
