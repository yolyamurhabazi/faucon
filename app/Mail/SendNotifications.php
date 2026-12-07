<?php

namespace App\Mail;

use App\Services\Email\EmailCategoryRegistry;
use App\Services\Email\EmailAssetResolver;
use Illuminate\Mail\Mailable;
use Illuminate\Queue\SerializesModels;

class SendNotifications extends Mailable
{
    use SerializesModels;

    public $notification;

    /**
     * Create a new message instance.
     *
     * @return void
     */
    public function __construct($notification)
    {
        $this->notification = $notification;
    }

    /**
     * Build the message.
     *
     * @return $this
     */
    public function build()
    {
        $notification = EmailCategoryRegistry::present((array) $this->notification);

        if (!empty($notification)) {
            $generalSettings = getGeneralSettings();
            $assetResolver = app(EmailAssetResolver::class);
            $notification['content_image'] = $assetResolver->image(
                $notification['content_image'] ?? null,
                $notification['content_title'] ?? $notification['title']
            );
            $resolvedAttachments = $assetResolver->attachments((array) ($notification['attachments'] ?? []));
            $notification['attachments'] = array_map(function (array $attachment) {
                $attachment['size_label'] = $attachment['size'] >= 1048576
                    ? number_format($attachment['size'] / 1048576, 1) . ' MB'
                    : max(1, (int) ceil($attachment['size'] / 1024)) . ' KB';

                return $attachment;
            }, $resolvedAttachments);
            $this->notification = $notification;

            $mail = $this->subject($notification['title'])
                ->from(config('mail.from.address'), config('mail.from.name'));

            // Historical newsletter calls used "cc" for bulk recipients. Treat
            // that field as BCC so recipients are never exposed to each other.
            $blindCopies = $notification['bcc'] ?? $notification['cc'] ?? [];
            if (!empty($blindCopies)) {
                $blindCopies = array_values(array_unique(array_filter(
                    (array) $blindCopies,
                    fn ($email) => is_string($email) && filter_var($email, FILTER_VALIDATE_EMAIL)
                )));

                if (!empty($blindCopies)) {
                    $mail->bcc($blindCopies);
                }
            }

            foreach ($resolvedAttachments as $attachment) {
                $mail->attach($attachment['path'], [
                    'as' => $attachment['name'],
                    'mime' => $attachment['mime'],
                ]);
            }

            return $mail->view([
                'html' => 'design_1.web.emails.notification',
                'text' => 'design_1.web.emails.notification_text',
            ], [
                    'notification' => $notification,
                    'generalSettings' => $generalSettings
                ]);
        }
    }
}
