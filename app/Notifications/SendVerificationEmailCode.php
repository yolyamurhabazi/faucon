<?php

namespace App\Notifications;

use Illuminate\Notifications\Messages\MailMessage;
use Illuminate\Notifications\Notification;
use Illuminate\Support\Facades\URL;

class SendVerificationEmailCode extends Notification
{
    private $notifiable;

    /**
     * Create a new notification instance.
     *
     * @return void
     */
    public function __construct($notifiable)
    {
        $this->notifiable = $notifiable;
    }

    /**
     * Get the notification's delivery channels.
     *
     * @param mixed $notifiable
     * @return array
     */
    public function via($notifiable)
    {
        return ['mail'];
    }

    /**
     * Get the mail representation of the notification.
     *
     * @param mixed $notifiable
     * @return \Illuminate\Notifications\Messages\MailMessage
     */
    public function toMail($notifiable)
    {
        $generalSettings = getGeneralSettings();
        $siteName = $generalSettings['site_name'] ?? config('app.name', 'FAUCON TECH');
        $subject = trans('auth.email_verification_subject', ['site' => $siteName]);
        $remainingSeconds = max(60, (int) $notifiable->expired_at - time());
        $expiresAt = now()->addSeconds($remainingSeconds);
        $confirmationUrl = URL::temporarySignedRoute(
            'verification.email.confirm',
            $expiresAt,
            ['verification' => $notifiable->getKey()]
        );

        $confirm = [
            'title' => trans('auth.email_verification_title'),
            'email' => $notifiable->email,
            'site_name' => $siteName,
            'code' => $notifiable->code,
            'action_url' => $confirmationUrl,
            'expires_in_minutes' => max(1, (int) ceil($remainingSeconds / 60)),
        ];

        return (new MailMessage)
            ->subject($subject)
            ->from(config('mail.from.address'), config('mail.from.name'))
            ->view([
                'html' => 'design_1.web.emails.confirmCode',
                'text' => 'design_1.web.emails.confirmCode_text',
            ], [
                'confirm' => $confirm,
                'generalSettings' => $generalSettings
            ]);
    }

    /**
     * Get the array representation of the notification.
     *
     * @param mixed $notifiable
     * @return array
     */
    public function toArray($notifiable)
    {
        return [
            //
        ];
    }
}
