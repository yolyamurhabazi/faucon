<?php

namespace App\Mail;

use App\Services\Email\EmailCategoryRegistry;
use Illuminate\Bus\Queueable;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Mail\Mailable;
use Illuminate\Queue\SerializesModels;

class sendContactReply extends Mailable
{
    use Queueable, SerializesModels;

    public $contact;

    /**
     * Create a new message instance.
     *
     * @return void
     */
    public function __construct($contact)
    {
        $this->contact = $contact;
    }

    /**
     * Build the message.
     *
     * @return $this
     */
    public function build()
    {
        $contact = $this->contact;

        if (!empty($contact)) {
            $generalSettings = getGeneralSettings();
            $notification = EmailCategoryRegistry::present([
                'title' => $contact->subject,
                'message' => $contact->reply,
                'category' => 'support',
                'action_url' => url('/contact'),
                'action_label' => trans('transactional_email.action_support'),
                'recipient_name' => $contact->name,
            ]);

            return $this->subject($notification['title'])
                ->from(config('mail.from.address'), config('mail.from.name'))
                ->view([
                    'html' => 'design_1.web.emails.contact',
                    'text' => 'design_1.web.emails.contact_text',
                ], [
                    'contact' => $contact,
                    'notification' => $notification,
                    'generalSettings' => $generalSettings
                ]);
        }
    }
}
