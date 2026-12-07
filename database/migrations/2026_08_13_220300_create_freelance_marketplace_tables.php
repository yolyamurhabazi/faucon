<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration {
    public function up(): void
    {
        Schema::create('freelance_missions', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('client_id');
            $table->nullableMorphs('publisher');
            $table->string('slug')->unique();
            $table->string('title');
            $table->longText('description');
            $table->unsignedBigInteger('budget_min_minor')->nullable();
            $table->unsignedBigInteger('budget_max_minor')->nullable();
            $table->string('currency', 3)->default('USD');
            $table->enum('budget_type', ['fixed', 'hourly', 'negotiable'])->default('fixed');
            $table->date('deadline')->nullable();
            $table->enum('visibility', ['public', 'connections', 'invited'])->default('public');
            $table->enum('status', ['draft', 'published', 'awarded', 'in_progress', 'completed', 'canceled'])->default('draft');
            $table->timestamps();
            $table->softDeletes();
            $table->foreign('client_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('freelance_services', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('freelancer_id');
            $table->string('slug')->unique();
            $table->string('title');
            $table->longText('description');
            $table->string('cover_image')->nullable();
            $table->enum('status', ['draft', 'published', 'paused'])->default('draft');
            $table->timestamps();
            $table->softDeletes();
            $table->foreign('freelancer_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('freelance_service_packages', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('service_id');
            $table->enum('tier', ['basic', 'standard', 'premium']);
            $table->string('title');
            $table->text('description')->nullable();
            $table->unsignedBigInteger('price_minor');
            $table->string('currency', 3)->default('USD');
            $table->unsignedInteger('delivery_days');
            $table->unsignedInteger('revisions')->default(0);
            $table->json('deliverables')->nullable();
            $table->timestamps();
            $table->unique(['service_id', 'tier'], 'service_package_tier_unique');
            $table->foreign('service_id')->references('id')->on('freelance_services')->cascadeOnDelete();
        });

        Schema::create('freelance_proposals', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('mission_id');
            $table->unsignedInteger('freelancer_id');
            $table->unsignedBigInteger('amount_minor');
            $table->string('currency', 3);
            $table->unsignedInteger('delivery_days');
            $table->longText('cover_letter');
            $table->enum('status', ['submitted', 'shortlisted', 'accepted', 'rejected', 'withdrawn'])->default('submitted');
            $table->timestamps();
            $table->unique(['mission_id', 'freelancer_id'], 'mission_freelancer_proposal_unique');
            $table->foreign('mission_id')->references('id')->on('freelance_missions')->cascadeOnDelete();
            $table->foreign('freelancer_id')->references('id')->on('users')->cascadeOnDelete();
        });

        Schema::create('freelance_contracts', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedInteger('client_id');
            $table->unsignedInteger('freelancer_id');
            $table->unsignedBigInteger('mission_id')->nullable();
            $table->unsignedBigInteger('service_id')->nullable();
            $table->unsignedInteger('version')->default(1);
            $table->longText('terms');
            $table->unsignedBigInteger('total_minor');
            $table->unsignedBigInteger('commission_minor')->default(0);
            $table->string('currency', 3);
            $table->enum('status', ['draft', 'pending_acceptance', 'active', 'completed', 'canceled', 'disputed'])->default('draft');
            $table->timestamp('client_accepted_at')->nullable();
            $table->timestamp('freelancer_accepted_at')->nullable();
            $table->timestamps();
            $table->softDeletes();
            $table->foreign('client_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('freelancer_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('mission_id')->references('id')->on('freelance_missions')->nullOnDelete();
            $table->foreign('service_id')->references('id')->on('freelance_services')->nullOnDelete();
        });

        Schema::create('freelance_milestones', function (Blueprint $table) {
            $table->id();
            $table->unsignedBigInteger('contract_id');
            $table->string('title');
            $table->text('description')->nullable();
            $table->unsignedBigInteger('amount_minor');
            $table->date('due_date')->nullable();
            $table->enum('status', ['pending', 'funding_pending', 'funded', 'submitted', 'revision_requested', 'approved', 'released', 'refunded', 'disputed'])->default('pending');
            $table->timestamp('submitted_at')->nullable();
            $table->timestamp('approved_at')->nullable();
            $table->timestamps();
            $table->foreign('contract_id')->references('id')->on('freelance_contracts')->cascadeOnDelete();
        });

        Schema::create('marketplace_payment_ledger', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('contract_id');
            $table->unsignedBigInteger('milestone_id')->nullable();
            $table->string('provider')->nullable();
            $table->string('provider_reference')->nullable();
            $table->string('idempotency_key')->unique();
            $table->enum('operation', ['authorize', 'capture', 'release', 'refund', 'fee', 'payout']);
            $table->unsignedBigInteger('amount_minor');
            $table->string('currency', 3);
            $table->enum('status', ['pending', 'processing', 'succeeded', 'failed', 'reversed'])->default('pending');
            $table->json('metadata')->nullable();
            $table->timestamps();
            $table->foreign('contract_id')->references('id')->on('freelance_contracts')->cascadeOnDelete();
            $table->foreign('milestone_id')->references('id')->on('freelance_milestones')->nullOnDelete();
        });

        Schema::create('freelance_disputes', function (Blueprint $table) {
            $table->id();
            $table->uuid('public_id')->unique();
            $table->unsignedBigInteger('contract_id');
            $table->unsignedBigInteger('milestone_id')->nullable();
            $table->unsignedInteger('opened_by');
            $table->unsignedInteger('moderator_id')->nullable();
            $table->text('reason');
            $table->text('resolution')->nullable();
            $table->enum('status', ['open', 'under_review', 'resolved', 'closed'])->default('open');
            $table->timestamps();
            $table->foreign('contract_id')->references('id')->on('freelance_contracts')->cascadeOnDelete();
            $table->foreign('milestone_id')->references('id')->on('freelance_milestones')->nullOnDelete();
            $table->foreign('opened_by')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('moderator_id')->references('id')->on('users')->nullOnDelete();
        });

        Schema::create('professional_reviews', function (Blueprint $table) {
            $table->id();
            $table->unsignedInteger('reviewer_id');
            $table->unsignedInteger('reviewee_id');
            $table->morphs('reviewable');
            $table->unsignedTinyInteger('rating');
            $table->json('dimensions')->nullable();
            $table->text('body')->nullable();
            $table->text('response')->nullable();
            $table->enum('status', ['published', 'pending', 'hidden'])->default('published');
            $table->timestamps();
            $table->unique(['reviewer_id', 'reviewable_type', 'reviewable_id'], 'professional_review_unique');
            $table->foreign('reviewer_id')->references('id')->on('users')->cascadeOnDelete();
            $table->foreign('reviewee_id')->references('id')->on('users')->cascadeOnDelete();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('professional_reviews');
        Schema::dropIfExists('freelance_disputes');
        Schema::dropIfExists('marketplace_payment_ledger');
        Schema::dropIfExists('freelance_milestones');
        Schema::dropIfExists('freelance_contracts');
        Schema::dropIfExists('freelance_proposals');
        Schema::dropIfExists('freelance_service_packages');
        Schema::dropIfExists('freelance_services');
        Schema::dropIfExists('freelance_missions');
    }
};
