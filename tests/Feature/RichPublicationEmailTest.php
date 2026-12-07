<?php

namespace Tests\Feature;

use App\Mail\SendNotifications;
use App\Models\EmailPreference;
use App\Models\Job;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Models\PublicationEmailDelivery;
use App\Models\ResearchRecord;
use App\Models\Startup;
use App\Models\Support;
use App\Models\SupportConversation;
use App\Services\Email\PublicationAnnouncementService;
use App\Services\Email\EmailAssetResolver;
use App\Services\Email\SupportEmailContextService;
use App\User;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\URL;
use Illuminate\Support\Str;
use Tests\TestCase;

class RichPublicationEmailTest extends TestCase
{
    use DatabaseTransactions;

    public function test_all_publication_types_send_targeted_rich_emails_once(): void
    {
        $originalMailer = app('mail.manager');
        Mail::fake();
        config()->set('mail.notifications_enabled', true);
        config()->set('mail.discovery_enabled', true);

        [$owner, $recipient] = $this->connectedAudience();
        $image = '/assets/brand/faucon-tech-logo.png';

        $project = ProfessionalProject::query()->create([
            'owner_id' => $owner->id,
            'slug' => 'email-project-' . Str::lower(Str::random(8)),
            'title' => 'Plateforme solaire communautaire',
            'summary' => 'Un projet concret qui relie compétences, équipes et impact local.',
            'cover_image' => $image,
            'visibility' => 'public',
            'status' => 'published',
            'looking_for_collaborators' => true,
        ]);

        $startup = Startup::query()->create([
            'owner_id' => $owner->id,
            'slug' => 'email-startup-' . Str::lower(Str::random(8)),
            'name' => 'Faucon Energy Lab',
            'tagline' => 'Accélérer les solutions énergétiques africaines.',
            'sector' => 'CleanTech',
            'stage' => 'mvp',
            'country' => 'CD',
            'cover_image' => $image,
            'status' => 'published',
        ]);

        $research = ResearchRecord::query()->create([
            'owner_id' => $owner->id,
            'slug' => 'email-research-' . Str::lower(Str::random(8)),
            'type' => 'journal_article',
            'language' => 'fr',
            'status' => 'published',
            'publication_claim' => 'community_deposit',
            'access_level' => 'public',
            'rights_confirmed' => true,
            'publication_date' => now()->toDateString(),
            'published_at' => now(),
            'cover_image' => $image,
        ]);
        $research->translations()->create([
            'locale' => 'fr',
            'title' => 'Apprentissage explicable et employabilité',
            'abstract' => 'Une étude documentée sur le passage de la formation à un résultat professionnel vérifiable.',
        ]);
        $research->translations()->create([
            'locale' => 'en',
            'title' => 'Explainable learning and employability',
            'abstract' => 'A documented study of learning-to-work outcomes.',
        ]);

        $job = Job::query()->create([
            'slug' => 'email-job-' . Str::lower(Str::random(8)),
            'creator_id' => $owner->id,
            'cover_image' => $image,
            'private' => false,
            'work_arrangement' => 'remote',
            'payment_type' => 'negotiable',
            'payment_period' => 'month',
            'status' => 'publish',
            'created_at' => time(),
            'updated_at' => time(),
        ]);
        $job->translations()->create([
            'locale' => 'fr',
            'title' => 'Ingénieur Laravel senior',
            'summary' => 'Construire des services fiables pour une plateforme éducative à fort impact.',
            'description' => 'Mission internationale à distance.',
        ]);
        $job->translations()->create([
            'locale' => 'en',
            'title' => 'Senior Laravel Engineer',
            'summary' => 'Build reliable services for a high-impact education platform.',
            'description' => 'International remote position.',
        ]);

        $service = app(PublicationAnnouncementService::class);
        $this->assertSame(1, $service->announce($project));
        $this->assertSame(1, $service->announce($startup));
        $this->assertSame(1, $service->announce($research));
        $this->assertSame(1, $service->announce($job));

        Mail::assertSent(SendNotifications::class, 4);
        $categories = Mail::sent(SendNotifications::class)
            ->map(fn (SendNotifications $mail) => $mail->notification['category'] ?? null)
            ->sort()->values()->all();
        $this->assertSame(['career', 'project', 'research', 'startup'], $categories);

        $projectMail = Mail::sent(SendNotifications::class)
            ->first(fn (SendNotifications $mail) => ($mail->notification['category'] ?? null) === 'project');
        $this->assertDatabaseCount('publication_email_deliveries', 4);
        $this->assertSame(0, $service->announce($project));
        Mail::assertSent(SendNotifications::class, 4);
        $this->assertSame(4, PublicationEmailDelivery::query()->where('status', 'sent')->count());
        $this->assertDatabaseHas('notifications', [
            'user_id' => $recipient->id,
            'title' => 'Un nouveau projet vient d’être publié',
        ]);

        Mail::swap($originalMailer);
        $html = (string) (new SendNotifications($projectMail->notification))->render();
        $this->assertStringContainsString('Plateforme solaire communautaire', $html);
        $this->assertStringContainsString('impact local', $html);
        $this->assertStringContainsString('Montserrat', $html);
        $this->assertMatchesRegularExpression('/(?:cid:|faucon-tech-logo\.png)/', $html);
    }

    public function test_private_content_and_disabled_preferences_are_not_emailed(): void
    {
        Mail::fake();
        config()->set('mail.notifications_enabled', true);
        config()->set('mail.discovery_enabled', true);

        [$owner, $recipient] = $this->connectedAudience();
        EmailPreference::query()->updateOrCreate(['user_id' => $recipient->id], ['new_projects' => false]);

        $optedOut = ProfessionalProject::query()->create([
            'owner_id' => $owner->id,
            'slug' => 'opted-out-project-' . Str::lower(Str::random(8)),
            'title' => 'Publication désactivée',
            'visibility' => 'public',
            'status' => 'published',
        ]);
        $private = ProfessionalProject::query()->create([
            'owner_id' => $owner->id,
            'slug' => 'private-email-project-' . Str::lower(Str::random(8)),
            'title' => 'Projet confidentiel',
            'visibility' => 'private',
            'status' => 'published',
        ]);

        $service = app(PublicationAnnouncementService::class);
        $this->assertSame(0, $service->announce($optedOut));
        $this->assertSame(0, $service->announce($private));
        Mail::assertNothingSent();
        $this->assertDatabaseHas('publication_email_deliveries', [
            'user_id' => $recipient->id,
            'publishable_id' => $optedOut->id,
            'status' => 'skipped',
            'failure_code' => 'preference_disabled',
        ]);
        $this->assertDatabaseMissing('publication_email_deliveries', [
            'publishable_type' => $private->getMorphClass(),
            'publishable_id' => $private->id,
        ]);
    }

    public function test_signed_unsubscribe_disables_only_one_discovery_category(): void
    {
        $user = User::query()->whereNotNull('email')->firstOrFail();
        $url = URL::signedRoute('email-preferences.unsubscribe', [
            'userId' => $user->id,
            'category' => 'research',
        ]);

        $this->get($url)->assertRedirect('/');
        $preference = EmailPreference::query()->where('user_id', $user->id)->firstOrFail();
        $this->assertFalse($preference->new_research);
        $this->assertTrue($preference->new_jobs);
        $this->assertTrue($preference->new_projects);
        $this->assertTrue($preference->new_startups);
        $this->get($url . '&tampered=1')->assertForbidden();
    }

    public function test_support_email_embeds_an_image_and_attaches_only_safe_files(): void
    {
        config()->set('mail.content_attachments_enabled', true);
        $sender = User::query()->whereNotNull('email')->firstOrFail();
        $image = '/assets/brand/faucon-tech-logo.png';

        $support = new Support(['title' => 'Aide pour mon inscription']);
        $support->id = 8421;
        $conversation = new SupportConversation([
            'message' => 'Voici la capture qui explique précisément le problème rencontré.',
            'attach' => $image,
        ]);
        $conversation->setRelation('sender', $sender);
        $conversation->setRelation('supporter', null);

        $context = app(SupportEmailContextService::class)->make($support, $conversation, url('/panel/support/8421/conversations'));
        $mail = new SendNotifications($context + ['title' => 'Réponse du support']);
        $html = (string) $mail->render();

        $this->assertStringContainsString('Aide pour mon inscription', $html);
        $this->assertStringContainsString('capture qui explique', $html);
        $this->assertStringContainsString(trans('transactional_email.attachments_title'), $html);
        $this->assertMatchesRegularExpression('/(?:cid:|faucon-tech-logo\.png)/', $html);
        $mail->assertHasAttachment(realpath(public_path('assets/brand/faucon-tech-logo.png')), [
            'as' => 'faucon-tech-logo.png',
            'mime' => 'image/png',
        ]);

        $unsafe = new SendNotifications([
            'title' => 'Pièce jointe refusée',
            'message' => 'Le fichier PHP ne doit jamais quitter le serveur.',
            'category' => 'support',
            'attachments' => [['path' => app_path('Helpers/helper.php')]],
        ]);
        $unsafe->render();
        $this->assertEmpty($unsafe->attachments);
    }

    public function test_preview_command_uses_the_same_rich_mail_pipeline(): void
    {
        Mail::fake();
        config()->set('mail.notifications_enabled', true);

        $this->artisan('mail:preview', [
            'email' => 'preview@example.com',
            '--type' => 'support',
        ])->assertExitCode(0);

        Mail::assertSent(SendNotifications::class, function (SendNotifications $mail) {
            return $mail->hasTo('preview@example.com')
                && ($mail->notification['category'] ?? null) === 'support'
                && !empty($mail->notification['attachments']);
        });

        $this->artisan('mail:preview', [
            'email' => 'preview@example.com',
            '--type' => 'unknown',
        ])->assertExitCode(2);
    }

    public function test_legacy_api_store_paths_resolve_inside_private_storage(): void
    {
        config()->set('mail.content_attachments_enabled', true);
        $relative = 'social/demo/network/collaborative-podcast.jpg';
        $this->assertFileExists(storage_path('app/' . $relative));

        $attachments = app(EmailAssetResolver::class)->attachments([
            ['path' => '/store/' . $relative, 'name' => 'capture-support.jpg'],
        ]);

        $this->assertCount(1, $attachments);
        $this->assertSame(realpath(storage_path('app/' . $relative)), $attachments[0]['path']);
        $this->assertSame('capture-support.jpg', $attachments[0]['name']);
    }

    private function connectedAudience(): array
    {
        $owner = User::query()->where('email', 'teacher@gmail.com')->firstOrFail();
        $recipient = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $recipient->update(['status' => User::$active, 'language' => 'fr']);

        DB::table('professional_blocks')
            ->where(fn ($query) => $query->where('blocker_id', $owner->id)->where('blocked_id', $recipient->id))
            ->orWhere(fn ($query) => $query->where('blocker_id', $recipient->id)->where('blocked_id', $owner->id))
            ->delete();

        $profile = ProfessionalProfile::query()->firstOrCreate(
            ['user_id' => $owner->id],
            ['slug' => 'email-owner-' . Str::lower(Str::random(8)), 'is_public' => true]
        );
        DB::table('professional_follows')->updateOrInsert([
            'user_id' => $recipient->id,
            'followable_type' => $profile->getMorphClass(),
            'followable_id' => $profile->id,
        ], ['created_at' => now(), 'updated_at' => now()]);

        return [$owner, $recipient];
    }
}
