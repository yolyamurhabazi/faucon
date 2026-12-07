<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('research_subjects', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('parent_id')->nullable();
            $table->string('slug')->unique();
            $table->json('synonyms')->nullable();
            $table->boolean('active')->default(true);
            $table->timestamps();
            $table->foreign('parent_id')->references('id')->on('research_subjects')->nullOnDelete();
            $table->index(['active', 'parent_id'], 'research_subjects_active_parent_idx');
        });

        Schema::create('research_subject_translations', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('research_subject_id');
            $table->string('locale', 12)->index();
            $table->string('title');
            $table->text('description')->nullable();
            $table->unique(['research_subject_id', 'locale'], 'research_subject_locale_unique');
            $table->foreign('research_subject_id')->references('id')->on('research_subjects')->cascadeOnDelete();
        });

        Schema::create('research_records', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('owner_id');
            $table->string('slug')->unique();
            $table->string('type', 40);
            $table->string('language', 12)->default('en');
            $table->string('status', 30)->default('draft');
            $table->string('publication_claim', 40)->default('community_deposit');
            $table->string('access_level', 20)->default('public');
            $table->boolean('rights_confirmed')->default(false);
            $table->string('license_code', 40)->nullable();
            $table->string('license_url')->nullable();
            $table->date('publication_date')->nullable();
            $table->timestamp('submitted_at')->nullable();
            $table->timestamp('published_at')->nullable();
            $table->timestamp('embargo_until')->nullable();
            $table->string('journal_title')->nullable();
            $table->string('volume', 40)->nullable();
            $table->string('issue', 40)->nullable();
            $table->string('page_range', 60)->nullable();
            $table->string('publisher')->nullable();
            $table->string('edition', 60)->nullable();
            $table->string('institution')->nullable();
            $table->string('degree')->nullable();
            $table->string('conference_name')->nullable();
            $table->string('country', 2)->nullable();
            $table->string('external_url')->nullable();
            $table->json('metadata')->nullable();
            $table->timestamps();
            $table->softDeletes();
            $table->foreign('owner_id')->references('id')->on('users')->cascadeOnDelete();
            $table->index(['status', 'access_level', 'published_at'], 'research_records_catalog_idx');
            $table->index(['type', 'language', 'publication_date'], 'research_records_facets_idx');
            $table->index(['owner_id', 'status'], 'research_records_owner_status_idx');
            $table->index(['status', 'embargo_until'], 'research_records_embargo_idx');
        });

        Schema::create('research_record_translations', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('research_record_id');
            $table->string('locale', 12)->index();
            $table->string('title');
            $table->longText('abstract')->nullable();
            $table->longText('description')->nullable();
            $table->longText('methodology')->nullable();
            $table->longText('results')->nullable();
            $table->longText('limitations')->nullable();
            $table->longText('context')->nullable();
            $table->unique(['research_record_id', 'locale'], 'research_record_locale_unique');
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
            $table->index(['locale', 'title'], 'research_record_translations_title_idx');
        });

        Schema::create('research_record_subjects', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('research_record_id');
            $table->unsignedBigInteger('research_subject_id');
            $table->boolean('is_primary')->default(false);
            $table->unique(['research_record_id', 'research_subject_id'], 'research_record_subject_unique');
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
            $table->foreign('research_subject_id')->references('id')->on('research_subjects')->cascadeOnDelete();
            $table->index(['research_subject_id', 'is_primary'], 'research_subject_primary_idx');
        });

        Schema::create('research_keywords', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('research_record_id');
            $table->string('keyword');
            $table->string('normalized_keyword')->index();
            $table->string('locale', 12)->nullable();
            $table->unique(['research_record_id', 'normalized_keyword'], 'research_record_keyword_unique');
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
        });

        Schema::create('research_contributors', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('research_record_id');
            $table->unsignedInteger('user_id')->nullable();
            $table->unsignedInteger('position')->default(1);
            $table->string('role', 40)->default('author');
            $table->string('given_name')->nullable();
            $table->string('family_name')->nullable();
            $table->string('display_name');
            $table->string('orcid', 32)->nullable();
            $table->boolean('orcid_verified')->default(false);
            $table->boolean('is_corresponding')->default(false);
            $table->timestamps();
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
            $table->foreign('user_id')->references('id')->on('users')->nullOnDelete();
            $table->index(['research_record_id', 'position'], 'research_contributors_order_idx');
            $table->index('orcid', 'research_contributors_orcid_idx');
        });

        Schema::create('research_affiliations', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('research_contributor_id');
            $table->string('name');
            $table->string('department')->nullable();
            $table->string('country', 2)->nullable();
            $table->string('ror_id', 64)->nullable();
            $table->timestamps();
            $table->foreign('research_contributor_id')->references('id')->on('research_contributors')->cascadeOnDelete();
            $table->index(['name', 'country'], 'research_affiliations_name_country_idx');
            $table->index('ror_id', 'research_affiliations_ror_idx');
        });

        Schema::create('research_identifiers', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('research_record_id');
            $table->string('scheme', 24);
            $table->string('value');
            $table->string('normalized_value');
            $table->boolean('verified')->default(false);
            $table->string('resolver_url')->nullable();
            $table->timestamps();
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
            $table->unique(['scheme', 'normalized_value'], 'research_identifier_scheme_value_unique');
            $table->index('research_record_id', 'research_identifiers_record_idx');
        });

        Schema::create('research_versions', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('research_record_id');
            $table->unsignedInteger('version_number')->default(1);
            $table->unsignedInteger('created_by');
            $table->string('status', 20)->default('current');
            $table->text('change_summary')->nullable();
            $table->json('metadata_snapshot')->nullable();
            $table->timestamp('published_at')->nullable();
            $table->timestamps();
            $table->unique(['research_record_id', 'version_number'], 'research_record_version_unique');
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
            $table->foreign('created_by')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('research_files', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('research_version_id');
            $table->string('role', 24)->default('primary');
            $table->string('storage_disk', 40)->default('local');
            $table->string('storage_path');
            $table->string('original_name');
            $table->string('mime_type', 100);
            $table->string('extension', 12)->nullable();
            $table->unsignedBigInteger('size_bytes');
            $table->string('checksum_sha256', 64);
            $table->string('access_level', 20)->default('inherit');
            $table->timestamp('embargo_until')->nullable();
            $table->string('virus_scan_status', 24)->default('pending');
            $table->text('scan_message')->nullable();
            $table->unsignedInteger('page_count')->nullable();
            $table->string('extracted_text_path')->nullable();
            $table->unsignedBigInteger('download_count')->default(0);
            $table->timestamps();
            $table->softDeletes();
            $table->foreign('research_version_id')->references('id')->on('research_versions')->cascadeOnDelete();
            $table->index(['research_version_id', 'role'], 'research_files_version_role_idx');
            $table->index('checksum_sha256', 'research_files_checksum_idx');
            $table->index(['access_level', 'embargo_until'], 'research_files_access_idx');
        });

        Schema::create('research_relations', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('research_record_id');
            $table->unsignedBigInteger('related_record_id')->nullable();
            $table->string('relation_type', 40);
            $table->string('external_identifier')->nullable();
            $table->string('external_url')->nullable();
            $table->timestamps();
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
            $table->foreign('related_record_id')->references('id')->on('research_records')->nullOnDelete();
            $table->index(['research_record_id', 'relation_type'], 'research_relations_type_idx');
        });

        Schema::create('research_references', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('research_record_id');
            $table->unsignedBigInteger('cited_record_id')->nullable();
            $table->unsignedInteger('position')->default(1);
            $table->string('doi')->nullable();
            $table->string('title')->nullable();
            $table->text('raw_citation');
            $table->json('authors')->nullable();
            $table->unsignedSmallInteger('publication_year')->nullable();
            $table->string('url')->nullable();
            $table->timestamps();
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
            $table->foreign('cited_record_id')->references('id')->on('research_records')->nullOnDelete();
            $table->index(['research_record_id', 'position'], 'research_references_order_idx');
            $table->index('doi', 'research_references_doi_idx');
        });

        Schema::create('research_editorial_decisions', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('research_record_id');
            $table->unsignedInteger('actor_id');
            $table->string('decision', 32);
            $table->text('reason')->nullable();
            $table->json('metadata')->nullable();
            $table->timestamp('created_at')->useCurrent();
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
            $table->foreign('actor_id')->references('id')->on('users')->cascadeOnDelete();
            $table->index(['research_record_id', 'created_at'], 'research_decisions_history_idx');
        });

        Schema::create('research_metric_events', function (Blueprint $table) {
            $table->id();
            $table->uuid('event_id')->unique();
            $table->unsignedBigInteger('research_record_id');
            $table->unsignedBigInteger('research_file_id')->nullable();
            $table->unsignedInteger('user_id')->nullable();
            $table->string('event_type', 32);
            $table->string('visitor_hash', 64)->nullable();
            $table->string('session_hash', 64)->nullable();
            $table->json('metadata')->nullable();
            $table->timestamp('occurred_at')->useCurrent();
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
            $table->foreign('research_file_id')->references('id')->on('research_files')->nullOnDelete();
            $table->foreign('user_id')->references('id')->on('users')->nullOnDelete();
            $table->index(['research_record_id', 'event_type', 'occurred_at'], 'research_metrics_record_type_idx');
            $table->index(['visitor_hash', 'event_type', 'occurred_at'], 'research_metrics_unique_idx');
        });

        Schema::create('research_metric_aggregates', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('research_record_id');
            $table->date('metric_date');
            $table->string('metric_type', 32);
            $table->unsignedBigInteger('total_count')->default(0);
            $table->unsignedBigInteger('unique_count')->default(0);
            $table->timestamps();
            $table->unique(['research_record_id', 'metric_date', 'metric_type'], 'research_metric_aggregate_unique');
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
        });

        Schema::create('research_saved_searches', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('user_id');
            $table->string('name');
            $table->json('filters');
            $table->boolean('alerts_enabled')->default(false);
            $table->timestamp('last_notified_at')->nullable();
            $table->timestamps();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('research_recordables', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('research_record_id');
            $table->morphs('recordable');
            $table->string('relation_role', 32)->default('reference');
            $table->timestamps();
            $table->unique(['research_record_id', 'recordable_type', 'recordable_id'], 'research_recordable_unique');
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
        });

        Schema::create('research_skill', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('research_record_id');
            $table->unsignedBigInteger('skill_id');
            $table->string('relation_type', 24)->default('demonstrates');
            $table->timestamps();
            $table->unique(['research_record_id', 'skill_id'], 'research_record_skill_unique');
            $table->foreign('research_record_id')->references('id')->on('research_records')->cascadeOnDelete();
            $table->foreign('skill_id')->references('id')->on('skills')->cascadeOnDelete();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('research_skill');
        Schema::dropIfExists('research_recordables');
        Schema::dropIfExists('research_saved_searches');
        Schema::dropIfExists('research_metric_aggregates');
        Schema::dropIfExists('research_metric_events');
        Schema::dropIfExists('research_editorial_decisions');
        Schema::dropIfExists('research_references');
        Schema::dropIfExists('research_relations');
        Schema::dropIfExists('research_files');
        Schema::dropIfExists('research_versions');
        Schema::dropIfExists('research_identifiers');
        Schema::dropIfExists('research_affiliations');
        Schema::dropIfExists('research_contributors');
        Schema::dropIfExists('research_keywords');
        Schema::dropIfExists('research_record_subjects');
        Schema::dropIfExists('research_record_translations');
        Schema::dropIfExists('research_records');
        Schema::dropIfExists('research_subject_translations');
        Schema::dropIfExists('research_subjects');
    }
};
