<?php

namespace App\Services\Email;

use App\Mail\SendNotifications;
use App\User;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Facades\Mail;
use Throwable;

class TransactionalEmailService
{
    public function sendToUser(User $user, array $notification): bool
    {
        if (empty($user->email)) {
            return false;
        }

        $notification['recipient_name'] = $notification['recipient_name'] ?? $user->full_name;

        return $this->sendToAddress(
            $user->email,
            $notification,
            $user->full_name,
            $user->language ?: getDefaultLocale()
        );
    }

    public function sendToAddress(string $email, array $notification, ?string $name = null, ?string $locale = null): bool
    {
        $email = trim($email);

        if (!config('mail.notifications_enabled') || !filter_var($email, FILTER_VALIDATE_EMAIL)) {
            return false;
        }

        $locale = mb_strtolower($locale ?: getDefaultLocale());
        $mailable = (new SendNotifications($notification))->locale($locale);

        try {
            Mail::to($email, $name)->send($mailable);

            Log::info('Transactional email accepted by the configured mailer.', [
                'recipient_hash' => hash('sha256', mb_strtolower($email)),
                'category' => $notification['category'] ?? EmailCategoryRegistry::categoryFor($notification['template'] ?? null),
                'template' => $notification['template'] ?? null,
            ]);

            return true;
        } catch (Throwable $exception) {
            Log::warning('Transactional email delivery failed.', [
                'recipient_hash' => hash('sha256', mb_strtolower($email)),
                'category' => $notification['category'] ?? EmailCategoryRegistry::categoryFor($notification['template'] ?? null),
                'template' => $notification['template'] ?? null,
                'exception' => get_class($exception),
                'message' => $exception->getMessage(),
            ]);

            return false;
        }
    }
}
