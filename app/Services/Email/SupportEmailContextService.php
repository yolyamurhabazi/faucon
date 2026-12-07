<?php

namespace App\Services\Email;

use App\Models\Support;
use App\Models\SupportConversation;

class SupportEmailContextService
{
    public function make(Support $support, SupportConversation $conversation, string $actionUrl): array
    {
        $conversation->loadMissing(['sender', 'supporter']);
        $attachment = $conversation->attach;
        $senderName = $conversation->sender?->full_name ?: $conversation->supporter?->full_name;

        return [
            'message' => trans('transactional_email.support_ticket_message'),
            'category' => 'support',
            'content_badge' => trans('transactional_email.support_ticket_badge'),
            'content_icon' => 'S',
            'content_title' => $support->title,
            'content_summary' => $conversation->message,
            'content_image' => $attachment ? ['source' => $attachment, 'alt' => $support->title] : null,
            'content_meta' => array_filter([
                trans('transactional_email.meta_ticket') => '#' . $support->id,
                trans('transactional_email.meta_sender') => $senderName,
            ]),
            'attachments' => $attachment ? [[
                'path' => $attachment,
                'name' => basename((string) parse_url($attachment, PHP_URL_PATH)),
            ]] : [],
            'action_url' => $actionUrl,
        ];
    }
}
