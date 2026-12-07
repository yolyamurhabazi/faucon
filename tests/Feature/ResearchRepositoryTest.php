<?php

namespace Tests\Feature;

use App\Http\Middleware\SessionValidity;
use App\Models\ProfessionalBlock;
use App\Models\ResearchRecord;
use App\Models\ResearchSubject;
use App\Models\ResearchMetricEvent;
use App\Services\Research\ResearchMetricsService;
use App\Services\Research\ResearchFileService;
use App\Services\Research\ResearchWorkflowService;
use App\User;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use Illuminate\Http\UploadedFile;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Storage;
use PHPUnit\Framework\Attributes\PreserveGlobalState;
use PHPUnit\Framework\Attributes\RunInSeparateProcess;
use Tests\TestCase;

class ResearchRepositoryTest extends TestCase
{
    use DatabaseTransactions;

    public function test_public_catalog_filters_and_renders_stable_record_url(): void
    {
        $record = ResearchRecord::query()->publicCatalog()->with('subjects')->firstOrFail();
        $subject = $record->subjects->first();
        $this->get('/research?type=' . $record->type . '&subject=' . $subject->slug)
            ->assertOk()->assertSee($record->title)->assertSee($record->canonical_url, false)
            ->assertSee($subject->title . ' (1)')
            ->assertSee('href="' . url('/research') . '"', false)
            ->assertSee('class="public-discovery-header__nav-item is-active"', false)
            ->assertSee('ui-action__icon', false);
        $this->get('/research/' . $record->public_id . '/wrong-slug')->assertRedirect($record->canonical_url);
        $this->get($record->canonical_url)->assertOk()->assertSee($record->title)->assertSee('application/ld+json', false);
    }

    public function test_drafts_and_private_metadata_are_not_in_public_catalog(): void
    {
        $owner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $draft = $this->draft($owner, 'A private unpublished research draft');
        $this->get('/research?search=' . urlencode($draft->title))->assertOk()->assertDontSee($draft->canonical_url, false);
        $this->get('/research/' . $draft->public_id . '/' . $draft->slug)->assertNotFound();
    }

    public function test_public_api_and_oai_expose_scholarly_metadata_without_private_user_fields(): void
    {
        $record = ResearchRecord::query()->publicCatalog()->firstOrFail();
        $headers = ['x-api-key' => getMobileAppGeneralSettings('api_key')];
        $response = $this->withHeaders($headers)->getJson('/api/v2/research?search=' . urlencode($record->title))
            ->assertOk()->assertJsonPath('success', true)->assertJsonPath('meta.api_version', 'v2');
        $payload = $response->getContent();
        $this->assertStringNotContainsString('user@gmail.com', $payload);
        $this->assertStringNotContainsString('"email"', $payload);
        $this->get('/oai/research?verb=Identify')->assertOk()->assertHeader('Content-Type', 'text/xml; charset=UTF-8')->assertSee('protocolVersion', false);
        $this->get('/oai/research?verb=ListRecords&metadataPrefix=oai_dc')->assertOk()->assertSee($record->public_id)->assertSee('oai_dc:dc', false);
    }

    public function test_citation_exports_are_available_in_bibtex_ris_and_csl_json(): void
    {
        $record = ResearchRecord::query()->publicCatalog()->firstOrFail();
        $this->get('/research/' . $record->public_id . '/cite.bib')->assertOk()->assertHeader('Content-Type', 'application/x-bibtex; charset=UTF-8')->assertSee('@article', false);
        $this->get('/research/' . $record->public_id . '/cite.ris')->assertOk()->assertSee('TY  - JOUR', false)->assertSee('ER  -', false);
        $this->get('/research/' . $record->public_id . '/cite.json')->assertOk()->assertSee('article-journal', false);
    }

    public function test_verified_learner_can_create_upload_and_submit_a_research_deposit(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        Storage::fake('research_private');
        $learner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $learner->update(['verified' => true]);
        $subject = ResearchSubject::query()->firstOrFail();
        $data = $this->formData($learner, $subject, 'Explainable recommendations in digital learning');

        $response = $this->actingAs($learner)->post('/panel/research', $data)->assertRedirect();
        $record = ResearchRecord::query()->where('owner_id', $learner->id)->whereTranslation('title', $data['title'])->firstOrFail();
        $this->actingAs($learner)->post('/panel/research/' . $record->public_id . '/files', [
            'file' => UploadedFile::fake()->createWithContent('paper.pdf', "%PDF-1.4\nresearch\n%%EOF"),
            'role' => 'primary', 'access_level' => 'inherit',
        ])->assertRedirect();
        $this->assertSame('not_configured', $record->currentVersion()->first()->files()->firstOrFail()->virus_scan_status);
        $this->actingAs($learner)->post('/panel/research/' . $record->public_id . '/submit')->assertRedirect();
        $this->assertSame('submitted', $record->fresh()->status);
    }

    public function test_new_research_uploads_can_use_the_private_s3_adapter(): void
    {
        Storage::fake('research_s3');
        config()->set('modernization.storage.s3_new_uploads', true);
        $owner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $record = $this->draft($owner, 'Private S3 adapter test');
        $version = $record->currentVersion()->firstOrFail();

        $file = app(ResearchFileService::class)->store(
            $record,
            $version,
            UploadedFile::fake()->createWithContent('private-paper.pdf', "%PDF-1.4\nprivate research\n%%EOF"),
            'primary'
        );

        $this->assertSame('research_s3', $file->storage_disk);
        Storage::disk('research_s3')->assertExists($file->storage_path);
        $this->assertSame('private', config('filesystems.disks.research_s3.visibility'));
    }

    public function test_research_file_migration_verifies_copy_and_keeps_source_for_rollback(): void
    {
        Storage::fake('research_private');
        Storage::fake('research_s3');
        config()->set('modernization.storage.s3_new_uploads', false);
        ResearchRecord::withoutEvents(function (): void {
            \App\Models\ResearchFile::query()->where('storage_disk', 'research_private')->update(['storage_disk' => 'legacy_test_skip']);
        });
        $owner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $record = $this->draft($owner, 'Verified research storage migration');
        $version = $record->currentVersion()->firstOrFail();
        $file = app(ResearchFileService::class)->store(
            $record,
            $version,
            UploadedFile::fake()->createWithContent('migration-paper.pdf', "%PDF-1.4\nmigration research\n%%EOF"),
            'primary'
        );

        $this->artisan('modernization:migrate-research-files', [
            '--from' => 'research_private',
            '--to' => 'research_s3',
            '--limit' => 1,
            '--commit' => true,
        ])->assertSuccessful();

        $this->assertSame('research_s3', $file->fresh()->storage_disk);
        Storage::disk('research_private')->assertExists($file->storage_path);
        Storage::disk('research_s3')->assertExists($file->storage_path);
    }

    #[RunInSeparateProcess]
    #[PreserveGlobalState(false)]
    public function test_admin_can_moderate_and_publish_without_erasing_history(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $owner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $admin = User::query()->where('email', 'admin@gmail.com')->firstOrFail();
        $owner->update(['verified' => true]);
        $record = $this->draft($owner, 'Moderated research lifecycle test');
        app(ResearchWorkflowService::class)->submit($record, $owner);
        $path = parse_url(getAdminPanelUrl('/research/records/' . $record->public_id . '/decision'), PHP_URL_PATH);
        $this->app['auth']->forgetGuards();
        $this->app['auth']->shouldUse('web');
        $indexPath = parse_url(getAdminPanelUrl('/research'), PHP_URL_PATH);
        $this->actingAs($admin, 'web')->get($indexPath)->assertOk()->assertSee(trans('research.research_governance'));
        $this->actingAs($admin, 'web')->post($path, ['decision' => 'approve'])->assertRedirect();
        $this->assertSame('published', $record->fresh()->status);
        $this->assertDatabaseHas('research_editorial_decisions', ['research_record_id' => $record->id, 'decision' => 'submitted']);
        $this->assertDatabaseHas('research_editorial_decisions', ['research_record_id' => $record->id, 'decision' => 'approve']);
    }

    public function test_guest_actions_require_login_and_blocks_hide_records(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $record = ResearchRecord::query()->publicCatalog()->firstOrFail();
        $this->post('/research/' . $record->public_id . '/comments', ['body' => 'Guest comment'])->assertRedirect('/login');
        $viewer = User::query()->where('email', 'teacher@gmail.com')->firstOrFail();
        ProfessionalBlock::query()->create(['blocker_id' => $viewer->id, 'blocked_id' => $record->owner_id]);
        $this->app['auth']->forgetGuards();
        $this->app['auth']->shouldUse('web');
        $this->actingAs($viewer, 'web')->get('/research?search=' . urlencode($record->title))->assertOk()->assertDontSee($record->canonical_url, false);
        $this->actingAs($viewer, 'web')->get($record->canonical_url)->assertNotFound();
    }

    public function test_owner_research_interface_renders_integrations(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $record = ResearchRecord::query()->publicCatalog()->firstOrFail();
        $owner = $record->owner;
        $this->actingAs($owner, 'web')->get('/panel/research/' . $record->public_id)
            ->assertOk()->assertSee(trans('research.lms_integrations'));
    }

    public function test_type_specific_metadata_is_validated(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $owner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $owner->update(['verified' => true]);
        $data = $this->formData($owner, ResearchSubject::query()->firstOrFail(), 'A thesis missing required academic metadata');
        $data['type'] = 'thesis'; unset($data['journal_title'], $data['institution'], $data['degree']);
        $this->actingAs($owner, 'web')->post('/panel/research', $data)->assertSessionHasErrors(['institution', 'degree']);
    }

    public function test_owner_can_add_structured_references_and_scientific_relations(): void
    {
        $this->withoutMiddleware(SessionValidity::class);
        $owner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $owner->update(['verified' => true]);
        $record = $this->draft($owner, 'Structured bibliography workflow');
        $related = ResearchRecord::query()->publicCatalog()->where('id', '!=', $record->id)->firstOrFail();
        $this->actingAs($owner, 'web')->post('/panel/research/' . $record->public_id . '/references', [
            'raw_citation' => 'Doe, J. (2025). Transparent learning systems.', 'doi' => 'https://doi.org/10.1000/example',
            'authors' => 'Doe, J.; Smith, A.', 'publication_year' => 2025,
        ])->assertRedirect();
        $this->actingAs($owner, 'web')->post('/panel/research/' . $record->public_id . '/relations', [
            'relation_type' => 'corrects', 'related_public_id' => $related->public_id,
        ])->assertRedirect();
        $this->assertDatabaseHas('research_references', ['research_record_id' => $record->id, 'doi' => '10.1000/example']);
        $this->assertDatabaseHas('research_relations', ['research_record_id' => $record->id, 'related_record_id' => $related->id, 'relation_type' => 'corrects']);
    }

    public function test_metric_events_are_deduplicated_and_aggregated(): void
    {
        $owner = User::query()->where('email', 'user@gmail.com')->firstOrFail();
        $record = $this->draft($owner, 'Metric aggregation test record');
        $request = Request::create('/research/test/download', 'GET', [], [], [], ['REMOTE_ADDR' => '192.0.2.25', 'HTTP_USER_AGENT' => 'Repository test client']);
        $metrics = app(ResearchMetricsService::class);
        $this->assertTrue($metrics->record($record, 'download', $request));
        $this->assertFalse($metrics->record($record, 'download', $request));
        $this->assertSame(1, ResearchMetricEvent::query()->where('research_record_id', $record->id)->where('event_type', 'download')->count());
        $this->artisan('research:aggregate-metrics', ['--date' => now()->toDateString()])->assertExitCode(0);
        $this->assertDatabaseHas('research_metric_aggregates', ['research_record_id' => $record->id, 'metric_date' => now()->toDateString(), 'metric_type' => 'download', 'total_count' => 1, 'unique_count' => 1]);
    }

    private function draft(User $owner, string $title): ResearchRecord
    {
        $subject = ResearchSubject::query()->firstOrFail();
        return app(ResearchWorkflowService::class)->createDraft($owner, $this->formData($owner, $subject, $title));
    }

    private function formData(User $owner, ResearchSubject $subject, string $title): array
    {
        return ['type' => 'journal_article', 'language' => 'en', 'locale' => 'en', 'title' => $title,
            'abstract' => 'A complete abstract used to test the moderated repository workflow.', 'publication_claim' => 'community_deposit',
            'access_level' => 'public', 'rights_confirmed' => true, 'license_code' => 'CC-BY-4.0',
            'journal_title' => 'Research test journal',
            'subject_ids' => [$subject->id], 'keywords' => ['learning', 'research'],
            'contributors' => [['display_name' => $owner->full_name, 'role' => 'author', 'is_corresponding' => true]], 'identifiers' => []];
    }
}
