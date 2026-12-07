<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void
    {
        Schema::create('professional_profiles', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('user_id')->unique();
            $table->uuid('public_id')->unique();
            $table->string('slug')->unique();
            $table->string('professional_title')->nullable();
            $table->text('summary')->nullable();
            $table->enum('availability', ['unavailable', 'open_to_work', 'open_to_freelance', 'open_to_both'])->default('unavailable');
            $table->string('location')->nullable();
            $table->string('preferred_work_arrangement')->nullable();
            $table->string('preferred_currency', 3)->nullable();
            $table->json('section_order')->nullable();
            $table->json('privacy')->nullable();
            $table->boolean('is_public')->default(true);
            $table->boolean('analytics_consent')->default(false);
            $table->timestamps();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('skill_categories', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('parent_id')->nullable();
            $table->string('slug')->unique();
            $table->boolean('active')->default(true);
            $table->timestamps();
            $table->foreign('parent_id')->references('id')->on('skill_categories')->nullOnDelete();
        });

        Schema::create('skill_category_translations', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('skill_category_id');
            $table->string('locale', 12);
            $table->string('title');
            $table->unique(['skill_category_id', 'locale'], 'skill_category_locale_unique');
            $table->foreign('skill_category_id')->references('id')->on('skill_categories')->cascadeOnDelete();
        });

        Schema::create('skills', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('category_id')->nullable();
            $table->string('slug')->unique();
            $table->json('synonyms')->nullable();
            $table->boolean('active')->default(true);
            $table->timestamps();
            $table->foreign('category_id')->references('id')->on('skill_categories')->nullOnDelete();
        });

        Schema::create('skill_translations', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('skill_id');
            $table->string('locale', 12);
            $table->string('title');
            $table->text('description')->nullable();
            $table->unique(['skill_id', 'locale'], 'skill_locale_unique');
            $table->foreign('skill_id')->references('id')->on('skills')->cascadeOnDelete();
        });

        Schema::create('skill_relations', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('skill_id');
            $table->unsignedBigInteger('related_skill_id');
            $table->enum('relation_type', ['related', 'parent', 'prerequisite'])->default('related');
            $table->unique(['skill_id', 'related_skill_id', 'relation_type'], 'skill_relation_unique');
            $table->foreign('skill_id')->references('id')->on('skills')->cascadeOnDelete();
            $table->foreign('related_skill_id')->references('id')->on('skills')->cascadeOnDelete();
        });

        Schema::create('skillables', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('skill_id');
            $table->string('skillable_type');
            $table->unsignedBigInteger('skillable_id');
            $table->enum('importance', ['required', 'preferred', 'related'])->default('related');
            $table->unsignedTinyInteger('target_level')->default(1);
            $table->unsignedTinyInteger('weight')->default(1);
            $table->unique(['skill_id', 'skillable_type', 'skillable_id'], 'skillable_unique');
            $table->index(['skillable_type', 'skillable_id']);
            $table->foreign('skill_id')->references('id')->on('skills')->cascadeOnDelete();
        });

        Schema::create('user_skills', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('user_id');
            $table->unsignedBigInteger('skill_id');
            $table->unsignedTinyInteger('level')->default(1);
            $table->unsignedTinyInteger('progress')->default(0);
            $table->enum('status', ['declared', 'learning', 'acquired', 'assessed', 'demonstrated', 'endorsed', 'verified'])->default('declared');
            $table->boolean('is_visible')->default(true);
            $table->timestamps();
            $table->unique(['user_id', 'skill_id'], 'user_skill_unique');
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('skill_id')->references('id')->on('skills')->cascadeOnDelete();
        });

        Schema::create('skill_evidences', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('user_id');
            $table->unsignedBigInteger('skill_id');
            $table->enum('evidence_type', ['declaration', 'course', 'quiz', 'assignment', 'certificate', 'project', 'endorsement', 'organization'])->default('declaration');
            $table->nullableMorphs('source');
            $table->unsignedInteger('issuer_id')->nullable();
            $table->unsignedTinyInteger('level')->default(1);
            $table->unsignedTinyInteger('score')->nullable();
            $table->json('metadata')->nullable();
            $table->timestamp('verified_at')->nullable();
            $table->timestamp('created_at')->useCurrent();
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('skill_id')->references('id')->on('skills')->cascadeOnDelete();
            $table->foreign('issuer_id')->references('id')->on('users')->nullOnDelete();
        });

        Schema::create('skill_endorsements', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('user_id');
            $table->unsignedBigInteger('skill_id');
            $table->unsignedInteger('endorser_id');
            $table->text('message')->nullable();
            $table->timestamps();
            $table->unique(['user_id', 'skill_id', 'endorser_id'], 'skill_endorsement_unique');
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('skill_id')->references('id')->on('skills')->cascadeOnDelete();
            $table->foreign('endorser_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('professional_connections', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('requester_id');
            $table->unsignedInteger('addressee_id');
            $table->enum('status', ['pending', 'accepted', 'declined', 'blocked'])->default('pending');
            $table->timestamps();
            $table->unique(['requester_id', 'addressee_id'], 'professional_connection_unique');
            $table->foreign('requester_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('addressee_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('professional_follows', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('user_id');
            $table->morphs('followable');
            $table->timestamps();
            $table->unique(['user_id', 'followable_type', 'followable_id'], 'professional_follow_unique');
            $table->foreign('user_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('portfolio_visits', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('professional_profile_id');
            $table->enum('source', ['profile', 'qr', 'share', 'search', 'direct'])->default('profile');
            $table->string('visitor_hash', 64)->nullable();
            $table->string('referrer')->nullable();
            $table->timestamp('created_at')->useCurrent();
            $table->index(['professional_profile_id', 'created_at']);
            $table->foreign('professional_profile_id')->references('id')->on('professional_profiles')->cascadeOnDelete();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('portfolio_visits');
        Schema::dropIfExists('professional_follows');
        Schema::dropIfExists('professional_connections');
        Schema::dropIfExists('skill_endorsements');
        Schema::dropIfExists('skill_evidences');
        Schema::dropIfExists('user_skills');
        Schema::dropIfExists('skillables');
        Schema::dropIfExists('skill_relations');
        Schema::dropIfExists('skill_translations');
        Schema::dropIfExists('skills');
        Schema::dropIfExists('skill_category_translations');
        Schema::dropIfExists('skill_categories');
        Schema::dropIfExists('professional_profiles');
    }
};
