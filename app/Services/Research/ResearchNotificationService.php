<?php

namespace App\Services\Research;

use App\Models\Notification;
use App\Services\Email\TransactionalEmailService;
use App\User;

class ResearchNotificationService
{
    private TransactionalEmailService $emailService;

    public function __construct(TransactionalEmailService $emailService)
    {
        $this->emailService = $emailService;
    }

    public function notify(int $userId, string $title, string $message, array $context = []): void
    {
        Notification::query()->create([
            'user_id' => $userId,
            'title' => mb_substr($title, 0, 255),
            'message' => $message,
            'sender' => Notification::$SystemSender,
            'type' => 'single',
            'created_at' => time(),
        ]);

        $user = User::query()->find($userId);
        if ($user) {
            $this->emailService->sendToUser($user, array_merge([
                'title' => $title,
                'message' => $message,
                'template' => 'research_alert',
                'category' => 'research',
                'action_url' => url('/research'),
                'action_label' => trans('transactional_email.action_research'),
            ], $context));
        }
    }
}
