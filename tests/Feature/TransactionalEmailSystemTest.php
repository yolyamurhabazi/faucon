<?php

namespace Tests\Feature;

use App\Mail\SendNotifications;
use App\Models\Newsletter;
use App\Models\Notification;
use App\Models\NotificationTemplate;
use App\Services\Email\EmailCategoryRegistry;
use App\Services\Research\ResearchNotificationService;
use App\User;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\URL;
use Tests\TestCase;

class TransactionalEmailSystemTest extends TestCase
{
    use DatabaseTransactions;

    public function test_every_configured_notification_template_has_an_email_category(): void
    {
        $knownCategories = [
            'system', 'administration', 'account', 'security', 'learning',
            'assessment', 'certificate', 'finance', 'meeting', 'commerce',
            'career', 'community', 'event', 'reward', 'reminder', 'support',
            'research', 'message', 'newsletter',
        ];

        foreach (NotificationTemplate::$notificationTemplateAssignSetting as $templates) {
            foreach ($templates as $template) {
                $category = EmailCategoryRegistry::categoryFor($template);
                $this->assertContains($category, $knownCategories, $template);
                $this->assertNotSame('transactional_email.category_' . $category, trans('transactional_email.category_' . $category));
                $this->assertNotSame('transactional_email.action_' . $category, trans('transactional_email.action_' . $category));
            }
        }

        $this->assertSame('certificate', EmailCategoryRegistry::categoryFor('new_certificate'));
        $this->assertSame('research', EmailCategoryRegistry::categoryFor('research_alert'));
    }

    public function test_certificate_email_has_brand_action_highlight_plain_text_and_sanitized_content(): void
    {
        app()->setLocale('fr');

        $mail = new SendNotifications([
            'title' => 'Certificat obtenu',
            'message' => '<p>Félicitations <strong>Aubin</strong>.</p><script>alert(1)</script>',
            'template' => 'new_certificate',
            'options' => ['[c.title]' => 'Développement Laravel'],
        ]);

        $html = (string) $mail->render();

        $this->assertStringContainsString('FAUCON TECH', $html);
        $this->assertStringContainsString(trans('transactional_email.category_certificate'), $html);
        $this->assertStringContainsString(trans('transactional_email.action_certificate'), $html);
        $this->assertStringContainsString('Développement Laravel', $html);
        $this->assertStringContainsString('/panel/certificates/my-achievements', $html);
        $this->assertStringNotContainsString('<script', $html);
        $this->assertSame('design_1.web.emails.notification_text', $mail->view['text']);
    }

    public function test_notification_fallback_stores_and_emails_without_an_admin_template(): void
    {
        Mail::fake();
        config()->set('mail.notifications_enabled', true);

        $user = User::query()->whereNotNull('email')->firstOrFail();
        $course = 'Course fallback ' . uniqid();

        $this->assertTrue(sendNotification('new_certificate', ['[c.title]' => $course], $user->id));

        $this->assertDatabaseHas('notifications', [
            'user_id' => $user->id,
            'title' => trans('transactional_email.certificate_title'),
        ]);

        Mail::assertSent(SendNotifications::class, function (SendNotifications $mail) use ($user, $course) {
            return $mail->hasTo($user->email)
                && $mail->notification['template'] === 'new_certificate'
                && $mail->notification['options']['[c.title]'] === $course;
        });
    }

    public function test_research_panel_notification_also_sends_a_contextual_email(): void
    {
        Mail::fake();
        config()->set('mail.notifications_enabled', true);

        $user = User::query()->whereNotNull('email')->firstOrFail();
        app(ResearchNotificationService::class)->notify(
            $user->id,
            'Nouvelle publication',
            'Une publication correspond à votre recherche.',
            ['action_url' => url('/research?search=laravel')]
        );

        $this->assertDatabaseHas('notifications', [
            'user_id' => $user->id,
            'title' => 'Nouvelle publication',
        ]);

        Mail::assertSent(SendNotifications::class, function (SendNotifications $mail) use ($user) {
            return $mail->hasTo($user->email)
                && $mail->notification['category'] === 'research'
                && str_contains($mail->notification['action_url'], '/research?search=laravel');
        });
    }

    public function test_signed_newsletter_unsubscribe_link_removes_only_its_subscription(): void
    {
        $newsletter = Newsletter::query()->create([
            'email' => 'unsubscribe-' . uniqid() . '@example.com',
            'created_at' => time(),
        ]);
        $other = Newsletter::query()->create([
            'email' => 'keep-' . uniqid() . '@example.com',
            'created_at' => time(),
        ]);

        $url = URL::signedRoute('newsletter.unsubscribe', ['newsletterId' => $newsletter->id]);
        $this->get($url)->assertRedirect('/');

        $this->assertDatabaseMissing('newsletters', ['id' => $newsletter->id]);
        $this->assertDatabaseHas('newsletters', ['id' => $other->id]);
        $this->get($url . '&tampered=1')->assertForbidden();
    }

    public function test_external_notification_email_is_disabled_during_tests_by_default(): void
    {
        config()->set('mail.notifications_enabled', false);

        $user = User::query()->whereNotNull('email')->firstOrFail();
        $sent = app(\App\Services\Email\TransactionalEmailService::class)->sendToUser($user, [
            'title' => 'No external delivery',
            'message' => 'This message must not leave the test process.',
        ]);

        $this->assertFalse($sent);
    }
}
